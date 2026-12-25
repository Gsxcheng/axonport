package desktop

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32      = windows.NewLazySystemDLL("shell32.dll")
	ole32        = windows.NewLazySystemDLL("ole32.dll")
	browse       = shell32.NewProc("SHBrowseForFolderW")
	pathOf       = shell32.NewProc("SHGetPathFromIDListEx")
	oleStart     = ole32.NewProc("OleInitialize")
	oleEnd       = ole32.NewProc("OleUninitialize")
	freeMem      = ole32.NewProc("CoTaskMemFree")
	picking      sync.Mutex
	pickFrom     []uint16 // where the open window starts
	pickCallback = sync.OnceValue(func() uintptr { return syscall.NewCallback(pickEvent) })
)

type browseInfo struct {
	owner, root uintptr
	name        *uint16
	title       *uint16
	flags       uint32
	event       uintptr
	param       uintptr
	image       int32
}

func pickEvent(wnd, msg, _, _ uintptr) uintptr {
	const initialized, setSelection = 1, 0x400 + 103
	if msg == initialized { // it belongs to no window, so it would open behind the browser
		user := windows.NewLazySystemDLL("user32.dll")
		const topmost, noMove, noSize = ^uintptr(0), 2, 1
		user.NewProc("SetWindowPos").Call(wnd, topmost, 0, 0, 0, 0, noMove|noSize)
		user.NewProc("SetForegroundWindow").Call(wnd)
		if len(pickFrom) > 1 {
			user.NewProc("SendMessageW").Call(wnd, setSelection, 1, uintptr(unsafe.Pointer(&pickFrom[0])))
		}
	}
	return 0
}

// PickFolder has the user choose a folder in a window of Windows.
func PickFolder(title, start string) (string, error) {
	if !picking.TryLock() {
		return "", windows.ERROR_BUSY
	}
	defer picking.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oleStart.Call(0)
	defer oleEnd.Call()
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	if pickFrom, err = windows.UTF16FromString(start); err != nil {
		return "", err
	}
	const onlyFolders, newLook = 1, 0x40
	b := browseInfo{name: &make([]uint16, windows.MAX_PATH)[0], title: t, flags: onlyFolders | newLook, event: pickCallback()}
	id, _, _ := browse.Call(uintptr(unsafe.Pointer(&b)))
	runtime.KeepAlive(&b)
	if id == 0 {
		return "", nil
	}
	defer freeMem.Call(id)
	out := make([]uint16, 32<<10)
	if ok, _, err := pathOf.Call(id, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), 0); ok == 0 {
		return "", err
	}
	return windows.UTF16ToString(out), nil
}
