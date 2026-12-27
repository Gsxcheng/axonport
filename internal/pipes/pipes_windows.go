package pipes

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Errors as Node.js numbers them on Windows.
const (
	notFound   = -4058 // ENOENT
	noAccess   = -4092 // EACCES
	badRequest = -4071 // EINVAL
	unknown    = -4094
)

// find looks for a program as Node.js does: not for scripts, which it starts
// through a shell only.
func find(name string) (string, int) {
	if name == "" {
		return "", badRequest
	}
	dirs := []string{""}
	if !strings.ContainsAny(name, `\/:`) {
		dirs = append([]string{"."}, filepath.SplitList(os.Getenv("PATH"))...)
	}
	ends := []string{".com", ".exe"}
	if filepath.Ext(name) != "" {
		ends = append([]string{""}, ends...)
	}
	for _, d := range dirs {
		for _, e := range ends {
			p := filepath.Join(strings.Trim(d, `"`), name+e)
			if i, err := os.Stat(p); err == nil && !i.IsDir() {
				if p, err = filepath.Abs(p); err != nil {
					return "", unknown
				}
				if x := strings.ToLower(filepath.Ext(p)); x == ".bat" || x == ".cmd" {
					return "", badRequest
				}
				return p, 0
			}
		}
	}
	return "", notFound
}

func prepare(c *exec.Cmd, a ask) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if a.Detached {
		c.SysProcAttr.CreationFlags |= windows.CREATE_NEW_PROCESS_GROUP
	}
	if a.Verbatim {
		c.SysProcAttr.CmdLine = strings.Join(a.Args, " ")
	}
}

// launch starts the program so that it ends when this helper is ended, which
// is what Node.js does to stop it. After release it may go on.
func launch(c *exec.Cmd) (release func(), err error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limit := func(flags uint32) {
		var i windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		i.BasicLimitInformation.LimitFlags = flags
		windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&i)), uint32(unsafe.Sizeof(i)))
	}
	limit(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
	if err := c.Start(); err != nil {
		return nil, err
	}
	if h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid)); err == nil {
		windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	return func() { limit(0) }, nil
}

func number(err error) int {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return noAccess
	case errors.Is(err, fs.ErrNotExist):
		return notFound
	}
	return unknown
}
