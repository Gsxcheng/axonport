//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

type group struct{ pgid int }

func prepare(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func adopt(cmd *exec.Cmd) (group, error) { return group{cmd.Process.Pid}, nil }

func (g group) kill() { syscall.Kill(-g.pgid, syscall.SIGKILL) }

// Hide does something only on Windows, where a console window would open.
func Hide(*exec.Cmd) {}
