package desktop

import (
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shortcut puts a shortcut on the user's desktop, in place of an earlier one of
// that name. icon is a program whose icon it shows.
func Shortcut(name, exe, args, icon string) error {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return err
	}
	return saveShortcut(filepath.Join(dir, name+".lnk"), exe, args, icon)
}

func saveShortcut(to, exe, args, icon string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oleStart.Call(0)
	defer oleEnd.Call()
	class, _ := windows.GUIDFromString("{00021401-0000-0000-C000-000000000046}") // ShellLink
	link, _ := windows.GUIDFromString("{000214F9-0000-0000-C000-000000000046}")  // IShellLinkW
	file, _ := windows.GUIDFromString("{0000010B-0000-0000-C000-000000000046}")  // IPersistFile
	const here = 1
	var l, f *object
	if r, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, here, uintptr(unsafe.Pointer(&link)), uintptr(unsafe.Pointer(&l))); int32(r) < 0 {
		return syscall.Errno(uint32(r))
	}
	defer l.call(release)
	// Their places in the table of IShellLinkW.
	const setFolder, setArguments, setIcon, setPath = 9, 11, 17, 20
	for _, s := range []struct {
		method int
		text   string
	}{{setPath, exe}, {setArguments, args}, {setFolder, filepath.Dir(exe)}, {setIcon, icon}} {
		p, err := windows.UTF16PtrFromString(s.text)
		if err != nil {
			return err
		}
		if s.text == "" {
			continue
		}
		if err := l.call(s.method, uintptr(unsafe.Pointer(p)), 0); err != nil {
			return err
		}
	}
	if err := l.call(query, uintptr(unsafe.Pointer(&file)), uintptr(unsafe.Pointer(&f))); err != nil {
		return err
	}
	defer f.call(release)
	p, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	const save = 6 // of IPersistFile
	return f.call(save, uintptr(unsafe.Pointer(p)), 1)
}

// object is a COM object: a pointer to the table of its methods.
type object struct{ table *[32]uintptr }

const query, release = 0, 2

func (o *object) call(method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.table[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 && method != release {
		return syscall.Errno(uint32(r))
	}
	return nil
}
