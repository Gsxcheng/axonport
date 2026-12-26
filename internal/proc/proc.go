// Package proc starts a program so that it and everything it starts can be
// stopped together, and goes away when this program does.
package proc

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type Spec struct {
	Command string
	Args    []string
	Dir     string
	Env     map[string]string
	Stderr  io.Writer
	Stdout  io.Writer // nil gives a pipe in Proc.Stdout
	// Enter puts the program into a cage before it starts. What it returns is
	// called after that.
	Enter func(*exec.Cmd) (func(), error)
}

type Proc struct {
	Stdin  io.WriteCloser
	Stdout io.ReadCloser
	cmd    *exec.Cmd
	group  group
	done   chan struct{}
	err    error
}

// ErrNotFound means the command is not installed or not on PATH.
var ErrNotFound = errors.New("command not found")

// extraPath holds folders where installers put things that a program started
// from the desktop may not have on its PATH yet.
func extraPath() []string {
	var out []string
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".cargo", "bin"))
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		out = append(out, filepath.Join(v, "Microsoft", "WinGet", "Links"), filepath.Join(v, "Programs", "nodejs"))
	}
	if v := os.Getenv("ProgramFiles"); v != "" {
		out = append(out, filepath.Join(v, "nodejs"))
	}
	if runtime.GOOS != "windows" {
		// What the shell's settings add to PATH is not there for a program
		// that the desktop starts.
		out = append(out, "/usr/local/bin", "/opt/homebrew/bin", "/opt/local/bin")
		if home, err := os.UserHomeDir(); err == nil {
			out = append(out, filepath.Join(home, ".volta", "bin"), filepath.Join(home, ".bun", "bin"), filepath.Join(home, ".deno", "bin"))
			if l, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "v*", "bin")); len(l) > 0 {
				slices.SortFunc(l, func(a, b string) int { return cmp.Compare(major(a), major(b)) })
				out = append(out, l[len(l)-1])
			}
		}
	}
	return out
}

// major is the number after the v in a folder of nvm.
func major(dir string) (n int) {
	fmt.Sscanf(filepath.Base(filepath.Dir(dir)), "v%d", &n)
	return n
}

// Setup adds those folders to PATH, once, at program start.
func Setup() {
	have := filepath.SplitList(os.Getenv("PATH"))
	for _, d := range extraPath() {
		if !slices.Contains(have, d) {
			have = append(have, d)
		}
	}
	os.Setenv("PATH", strings.Join(have, string(os.PathListSeparator)))
	// Most servers in Python need this package, and since version 49 there is
	// none ready for a Mac with Intel. Building it takes tools that few have,
	// so take the latest that comes ready.
	if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" && os.Getenv("UV_NO_BUILD_PACKAGE") == "" {
		os.Setenv("UV_NO_BUILD_PACKAGE", "cryptography")
	}
}

// Look finds a command on PATH.
func Look(name string) (string, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", ErrNotFound
	}
	return p, nil
}

// Direct names the program behind npx.cmd and npm.cmd. Those are batch files,
// and Windows mixes up their command line when an argument has a space in it.
func Direct(exe string, args []string) (string, []string) {
	name := strings.ToLower(filepath.Base(exe))
	if name != "npx.cmd" && name != "npm.cmd" {
		return exe, args
	}
	dir := filepath.Dir(exe)
	node, cli := filepath.Join(dir, "node.exe"), filepath.Join(dir, "node_modules", "npm", "bin", strings.TrimSuffix(name, ".cmd")+"-cli.js")
	for _, f := range []string{node, cli} {
		if _, err := os.Stat(f); err != nil {
			return exe, args
		}
	}
	return node, append([]string{cli}, args...)
}

func environ(extra map[string]string) []string {
	// Children need the whole environment: on Windows many programs fail
	// without SystemRoot, APPDATA and the like.
	env := os.Environ()
	add := map[string]string{"PYTHONUTF8": "1", "PYTHONUNBUFFERED": "1"}
	for k, v := range extra {
		add[k] = v
	}
	for k, v := range add {
		env = append(env, k+"="+v)
	}
	return env
}

func Start(s Spec) (*Proc, error) {
	exe, err := Look(s.Command)
	if err != nil {
		return nil, err
	}
	exe, s.Args = Direct(exe, s.Args)
	cmd := exec.Command(exe, s.Args...)
	cmd.Dir, cmd.Env, cmd.Stderr = s.Dir, environ(s.Env), s.Stderr
	cmd.WaitDelay = 2 * time.Second
	p := &Proc{cmd: cmd, done: make(chan struct{})}
	if p.Stdin, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if s.Stdout != nil {
		cmd.Stdout = s.Stdout
	} else {
		// An os.Pipe rather than StdoutPipe, so that Wait does not close it
		// before the last lines are read.
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		p.Stdout, cmd.Stdout = r, w
		defer w.Close()
	}
	prepare(cmd)
	if s.Enter != nil {
		leave, err := s.Enter(cmd)
		if err != nil {
			if p.Stdout != nil {
				p.Stdout.Close()
			}
			return nil, err
		}
		defer leave()
	}
	if err := cmd.Start(); err != nil {
		if p.Stdout != nil {
			p.Stdout.Close()
		}
		return nil, err
	}
	if p.group, err = adopt(cmd); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	go func() {
		p.err = cmd.Wait()
		p.group.kill() // whatever it left behind
		close(p.done)
	}()
	return p, nil
}

func (p *Proc) Pid() int              { return p.cmd.Process.Pid }
func (p *Proc) Done() <-chan struct{} { return p.done }

// Err is how it ended; call it after Done.
func (p *Proc) Err() error { return p.err }

// Stop closes stdin, gives the program a moment to end by itself, then ends
// it and everything it started.
func (p *Proc) Stop(grace time.Duration) {
	p.Stdin.Close()
	select {
	case <-p.done:
		return
	case <-time.After(grace):
	}
	p.group.kill()
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
	}
}
