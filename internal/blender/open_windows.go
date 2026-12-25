package blender

import (
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32       = windows.NewLazySystemDLL("user32.dll")
	getOwner     = user32.NewProc("GetWindow")
	getText      = user32.NewProc("GetWindowTextW")
	postMessage  = user32.NewProc("PostMessageW")
	isIconic     = user32.NewProc("IsIconic")
	showWindow   = user32.NewProc("ShowWindow")
	toFront      = user32.NewProc("SetForegroundWindow")
	collecting   sync.Mutex
	collected    []frame
	collectFrame = sync.OnceValue(func() uintptr { return syscall.NewCallback(collect) })
)

// frame is a main window of a Blender.
type frame struct {
	wnd   windows.HWND
	pid   uint32
	title string
}

func collect(wnd windows.HWND, _ uintptr) uintptr {
	b := make([]uint16, 1024)
	if n, _ := windows.GetClassName(wnd, &b[0], 64); windows.UTF16ToString(b[:n]) != "GHOST_WindowClass" || !windows.IsWindowVisible(wnd) {
		return 1
	}
	const owner = 4
	if o, _, _ := getOwner.Call(uintptr(wnd), owner); o != 0 {
		return 1
	}
	f := frame{wnd: wnd}
	windows.GetWindowThreadProcessId(wnd, &f.pid)
	n, _, _ := getText.Call(uintptr(wnd), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	f.title = windows.UTF16ToString(b[:n])
	collected = append(collected, f)
	return 1
}

func frames() []frame {
	collecting.Lock()
	defer collecting.Unlock()
	collected = nil
	windows.EnumWindows(collectFrame(), nil)
	return collected
}

// Opened lists the Blenders that run now.
func Opened() (out []Open) {
	out = running()
	if len(out) == 0 {
		return nil
	}
	for _, f := range frames() {
		for i := range out {
			if out[i].PID == f.pid && out[i].File == "" {
				out[i].File = fileOf(f.title)
			}
		}
	}
	return out
}

func running() (out []Open) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "blender.exe") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, e.ProcessID)
		if err != nil {
			continue
		}
		b := make([]uint16, 2048)
		n := uint32(len(b))
		if windows.QueryFullProcessImageName(h, 0, &b[0], &n) == nil {
			if r, _ := windows.WaitForSingleObject(h, 0); r != windows.WAIT_OBJECT_0 { // else it has ended already
				out = append(out, Open{PID: e.ProcessID, Exe: windows.UTF16ToString(b[:n])})
			}
		}
		windows.CloseHandle(h)
	}
	return out
}

// Leave asks a Blender to close, as the cross of its window does: it asks the
// user about work that is not saved, and they can still say no.
func Leave(pid uint32) error {
	err := error(windows.ERROR_NOT_FOUND)
	for _, f := range frames() {
		if f.pid != pid {
			continue
		}
		const wmClose = 0x10
		if r, _, e := postMessage.Call(uintptr(f.wnd), wmClose, 0, 0); r == 0 {
			return e
		}
		err = nil
		toFront.Call(uintptr(f.wnd))
	}
	return err
}

// Front brings the windows of a Blender to the front.
func Front(pid uint32) {
	for _, f := range frames() {
		if f.pid == pid {
			if r, _, _ := isIconic.Call(uintptr(f.wnd)); r != 0 {
				const restore = 9
				showWindow.Call(uintptr(f.wnd), restore)
			}
			toFront.Call(uintptr(f.wnd))
		}
	}
}
