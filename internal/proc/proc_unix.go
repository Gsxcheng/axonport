//go:build !windows

package proc

import (
	"io"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
)

// A group holds the program and what it starts. Beside it a shell waits for the
// end of this program, however that comes, and ends the group then.
type group struct {
	pgid  int
	watch *exec.Cmd
	hold  io.Closer
	once  *sync.Once
}

func prepare(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func adopt(cmd *exec.Cmd) (group, error) {
	g := group{pgid: cmd.Process.Pid, once: new(sync.Once)}
	w := exec.Command("/bin/sh", "-c", `read x; kill -9 "-$1"`, "sh", strconv.Itoa(g.pgid))
	w.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := w.StdinPipe()
	if err == nil {
		err = w.Start()
	}
	if err == nil { // the rest works without it
		g.watch, g.hold = w, in
	}
	return g, nil
}

func (g group) kill() {
	g.once.Do(func() { // the number may be another's later
		syscall.Kill(-g.pgid, syscall.SIGKILL)
		if g.watch != nil {
			g.watch.Process.Kill()
			g.watch.Wait()
			g.hold.Close()
		}
	})
}

// Hide does something only on Windows, where a console window would open.
func Hide(*exec.Cmd) {}
