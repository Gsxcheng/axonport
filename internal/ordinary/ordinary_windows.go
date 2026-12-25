// Package ordinary lets tests run as most people do: without the rights of an
// administrator. Test machines have them, and that hides what goes wrong
// without.
package ordinary

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Again starts this test program once more without those rights and returns
// its exit code. It does nothing in that second one and when there are none.
func Again() (code int, done bool) {
	const mark = "AXONPORT_TEST_ORDINARY"
	if os.Getenv(mark) != "" || !windows.GetCurrentProcessToken().IsElevated() {
		return 0, false
	}
	t, err := token()
	if err != nil {
		fmt.Println("no ordinary token:", err)
		return 1, true
	}
	exe, _ := os.Executable()
	c := exec.Command(exe, os.Args[1:]...)
	c.Env = append(os.Environ(), mark+"=1")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(t)}
	err = c.Run()
	var e *exec.ExitError
	if err != nil && !errors.As(err, &e) {
		fmt.Println("not started as an ordinary user:", err)
		return 1, true
	}
	return c.ProcessState.ExitCode(), true
}

func token() (windows.Token, error) {
	var base, t windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &base); err != nil {
		return 0, err
	}
	defer base.Close()
	const lua = 4
	if r, _, err := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken").Call(uintptr(base), lua, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&t))); r == 0 {
		return 0, err
	}
	user, err := base.GetTokenUser()
	if err != nil {
		return 0, err
	}
	// What it makes belongs to the user, and the user and Windows may use it.
	sid := user.User.Sid
	if err := windows.SetTokenInformation(t, windows.TokenOwner, (*byte)(unsafe.Pointer(&sid)), uint32(unsafe.Sizeof(sid))); err != nil {
		return 0, err
	}
	system, _ := windows.StringToSid("S-1-5-18")
	var list []windows.EXPLICIT_ACCESS
	for _, s := range []*windows.SID{sid, system} {
		list = append(list, windows.EXPLICIT_ACCESS{AccessPermissions: windows.GENERIC_ALL, AccessMode: windows.GRANT_ACCESS,
			Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(s)}})
	}
	acl, err := windows.ACLFromEntries(list, nil)
	if err != nil {
		return 0, err
	}
	if err := windows.SetTokenInformation(t, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&acl)), uint32(unsafe.Sizeof(acl))); err != nil {
		return 0, err
	}
	medium, _ := windows.StringToSid("S-1-16-8192")
	level := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: medium, Attributes: windows.SE_GROUP_INTEGRITY}}
	return t, windows.SetTokenInformation(t, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&level)), level.Size())
}
