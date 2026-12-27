package cage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Enter makes a command of the standard library run in the cage. The function
// it returns is for after the start.
func (id ID) Enter(c *exec.Cmd) (func(), error) {
	t, err := id.token()
	if err != nil {
		return nil, err
	}
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.Token = syscall.Token(t)
	return func() { t.Close() }, nil
}

// Room is a folder that only the user and the cage can open, for what programs
// in it need beside the project. It lies where every user may look at the
// names of the folders above: Node.js and others give up when they may not,
// which is so in the user's own folders.
func (id ID) Room() (string, error) {
	data, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(id))
	dir := filepath.Join(data, "axonport-"+hex.EncodeToString(sum[:6]))
	sid := me.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:%sD:P(A;OICI;FA;;;%s)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)", sid, sid))
	if err != nil {
		return "", err
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	err = windows.CreateDirectory(name, &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd})
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	// Other users of the computer can make folders there too.
	h, info, err := hold(dir, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	now, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return "", err
	}
	if owner, _, err := now.Owner(); err != nil || !owner.Equals(me.User.Sid) || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return "", fmt.Errorf("%s belongs to someone else", dir)
	}
	_, err = id.Open(dir)
	return dir, err
}

// Lend does nothing here: what the user keeps for themselves stays closed.
func (ID) Lend(string) error { return ErrUnsupported }
