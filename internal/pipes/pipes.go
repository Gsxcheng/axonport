// Package pipes lets Node.js talk with the programs that it starts when it is
// held in a project folder on Windows. See pipes.js, which runs in Node.js;
// the rest here is the helper that it starts.
package pipes

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

//go:embed pipes.js
var Script []byte

// Flag makes this program the helper; a folder with the question follows.
const Flag = "--pipes"

type ask struct {
	Port     int      `json:"port"`
	Token    string   `json:"token"`
	File     string   `json:"file"`
	Args     []string `json:"args"`
	Verbatim bool     `json:"verbatim"`
	Detached bool     `json:"detached"`
	Through  []int    `json:"through"`
}

// Helper starts a program for Node.js, and returns its exit code.
func Helper(dir string) int {
	fail := func(code int) int {
		os.WriteFile(filepath.Join(dir, "failed"), []byte(strconv.Itoa(code)), 0o600)
		return 1
	}
	var a ask
	for end := time.Now().Add(time.Minute); ; time.Sleep(3 * time.Millisecond) {
		b, err := os.ReadFile(filepath.Join(dir, "ask.json"))
		if err == nil {
			if json.Unmarshal(b, &a) != nil {
				return fail(unknown)
			}
			break
		}
		if _, err := os.Stat(dir); err != nil || time.Now().After(end) {
			return 1 // nobody is there any more
		}
	}
	exe, code := find(a.File)
	if code != 0 {
		return fail(code)
	}
	c := &exec.Cmd{Path: exe, Args: a.Args, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	prepare(c, a)
	var out sync.WaitGroup
	var theirs []io.Closer
	for _, i := range a.Through {
		conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port)))
		if err != nil {
			return fail(unknown)
		}
		fmt.Fprintf(conn, "%s%d", a.Token, i)
		r, w, err := os.Pipe()
		if err != nil {
			return fail(unknown)
		}
		if i == 0 {
			c.Stdin = r
			theirs = append(theirs, r)
			go func() { io.Copy(w, conn); w.Close(); io.Copy(io.Discard, conn) }()
			continue
		}
		if i == 1 {
			c.Stdout = w
		} else {
			c.Stderr = w
		}
		theirs = append(theirs, w)
		out.Go(func() {
			io.Copy(conn, r)
			conn.(*net.TCPConn).CloseWrite()
			io.Copy(io.Discard, conn) // until it has arrived
			conn.Close()
		})
	}
	release, err := launch(c)
	for _, f := range theirs {
		f.Close()
	}
	if err != nil {
		return fail(number(err))
	}
	c.Wait()
	// What it started may go on, with the same pipes.
	done := make(chan bool)
	go func() { out.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	release()
	return c.ProcessState.ExitCode()
}
