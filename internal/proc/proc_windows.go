package proc

import (
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A job object holds the program and everything it starts. Windows ends all of
// them when the last handle to the job closes, so nothing is left running if
// this program is killed.
type group struct{ job windows.Handle }

var ntResume = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

func prepare(cmd *exec.Cmd) {
	// Started suspended, so that it cannot start anything before it is in the job.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED,
	}
}

func adopt(cmd *exec.Cmd) (group, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return group{}, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	fail := func(err error) (group, error) { windows.CloseHandle(job); return group{}, err }
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fail(err)
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME,
		false, uint32(cmd.Process.Pid))
	if err != nil {
		return fail(err)
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return fail(err)
	}
	if st, _, _ := ntResume.Call(uintptr(h)); st != 0 {
		return fail(windows.NTStatus(st))
	}
	return group{job}, nil
}

func (g group) kill() { windows.TerminateJobObject(g.job, 1) }

// Hide keeps a helper program from opening a console window.
func Hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
