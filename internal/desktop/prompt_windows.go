package desktop

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The confirmation window is a plain system window and not a page: it comes up
// above everything else, needs no browser, and no other web page can reach it.

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")
	kernel = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClass    = user32.NewProc("RegisterClassExW")
	pCreateWindow     = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pIsDialogMessage  = user32.NewProc("IsDialogMessageW")
	pPostMessage      = user32.NewProc("PostMessageW")
	pPostQuit         = user32.NewProc("PostQuitMessage")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pMoveWindow       = user32.NewProc("MoveWindow")
	pShowWindow       = user32.NewProc("ShowWindow")
	pSetWindowText    = user32.NewProc("SetWindowTextW")
	pEnableWindow     = user32.NewProc("EnableWindow")
	pSetTimer         = user32.NewProc("SetTimer")
	pSendMessage      = user32.NewProc("SendMessageW")
	pGetDpi           = user32.NewProc("GetDpiForSystem")
	pSystemParameters = user32.NewProc("SystemParametersInfoW")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pMonitorFromPoint = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	pMonitorDpi       = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pMessageBeep      = user32.NewProc("MessageBeep")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pLoadIcon         = user32.NewProc("LoadIconW")
	pSysColorBrush    = user32.NewProc("GetSysColorBrush")
	pSetBkMode        = gdi32.NewProc("SetBkMode")
	pCreateFont       = gdi32.NewProc("CreateFontW")
	pDeleteObject     = gdi32.NewProc("DeleteObject")
	pGetModule        = kernel.NewProc("GetModuleHandleW")
	pUILanguage       = kernel.NewProc("GetUserDefaultUILanguage")
)

// Chinese says whether Windows itself is shown in Chinese.
func Chinese() bool {
	id, _, _ := pUILanguage.Call()
	return id&0x3ff == 0x04
}

type wndClass struct {
	size, style                        uint32
	proc                               uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	iconSm                             uintptr
}

type rect struct{ left, top, right, bottom int32 }

type winMsg struct {
	hwnd    uintptr
	message uint32
	wparam  uintptr
	lparam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmSetFont     = 0x0030
	wmCommand     = 0x0111
	wmTimer       = 0x0113
	wmColorStatic = 0x0138
	wmGone        = 0x8001 // ours: the call no longer waits
	idEsc         = 2      // what the Esc key sends
	idDeny        = 100
	idOnce        = 101
	idAlways      = 102
	idText        = 103
	guardFor      = 1200 * time.Millisecond // against a click meant for another window
)

// prompt is the window that is open; there is one at a time.
type prompt struct {
	q          Question
	hwnd, left uintptr
	yes        []uintptr // the buttons that allow
	shown      time.Time
	answer     string
}

var (
	promptMu   sync.Mutex
	promptNow  *prompt
	promptOnce sync.Once
	promptErr  error
	className  = u16("AxonPortPrompt")
	arrow      uintptr
)

func u16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

func setText(h uintptr, s string) { pSetWindowText.Call(h, uintptr(unsafe.Pointer(u16(s)))) }

func (p *prompt) tick() {
	setText(p.left, fmt.Sprintf(p.q.Countdown, max(0, (p.q.Until-time.Now().UnixMilli())/1000)))
	if time.Since(p.shown) >= guardFor {
		for _, b := range p.yes {
			pEnableWindow.Call(b, 1)
		}
	}
}

func promptProc(hwnd, msg, w, l uintptr) uintptr {
	p := promptNow
	if p != nil {
		switch uint32(msg) {
		case wmCommand:
			switch w & 0xffff {
			case idEsc:
				p.answer = answerBack
			case idDeny:
				p.answer = AnswerDeny
			case idOnce:
				p.answer = AnswerOnce
			case idAlways:
				p.answer = AnswerAlways
			default:
				return 0
			}
			pDestroyWindow.Call(hwnd)
			return 0
		case wmClose: // back to the small one
			p.answer = answerBack
			pDestroyWindow.Call(hwnd)
			return 0
		case wmGone:
			pDestroyWindow.Call(hwnd)
			return 0
		case wmTimer:
			p.tick()
			return 0
		case wmColorStatic: // white behind the texts, like the window itself
			pSetBkMode.Call(w, 1)
			b, _, _ := pSysColorBrush.Call(5)
			return b
		case wmDestroy:
			pPostQuit.Call(0)
			return 0
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, w, l)
	return r
}

// screen is the part of the screen in use, the one with the mouse, that the
// taskbar leaves free, and how many dots an inch has there.
func screen() (area rect, dpi int) {
	area, dpi = rect{right: 1024, bottom: 768}, 96
	pSystemParameters.Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0)
	if pGetDpi.Find() == nil {
		if d, _, _ := pGetDpi.Call(); d != 0 {
			dpi = int(d)
		}
	}
	var at struct{ x, y int32 }
	if ok, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&at))); ok == 0 {
		return area, dpi
	}
	m, _, _ := pMonitorFromPoint.Call(uintptr(uint32(at.x))|uintptr(uint32(at.y))<<32, 2) // the nearest
	info := struct {
		size       uint32
		full, work rect
		flags      uint32
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := pGetMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info))); m != 0 && ok != 0 {
		area = info.work
		var x, y uint32
		if pMonitorDpi.Find() == nil {
			if r, _, _ := pMonitorDpi.Call(m, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); r == 0 && x != 0 {
				dpi = int(x)
			}
		}
	}
	return area, dpi
}

func registerPrompt() {
	inst, _, _ := pGetModule.Call(0)
	arrow, _, _ = pLoadCursor.Call(0, 32512)
	icon, _, _ := pLoadIcon.Call(inst, uintptr(unsafe.Pointer(u16("APP"))))
	bg, _, _ := pSysColorBrush.Call(5)
	c := wndClass{proc: syscall.NewCallback(promptProc), instance: inst, icon: icon, cursor: arrow, background: bg, name: className}
	c.size = uint32(unsafe.Sizeof(c))
	if r, _, err := pRegisterClass.Call(uintptr(unsafe.Pointer(&c))); r == 0 {
		promptErr = err
	}
}

// Prompt asks in a small window at the bottom right, above the other windows
// and without taking the keyboard, and waits. The user can go on from it to a
// large one with everything. It returns "" when gone closed first.
func Prompt(q Question, gone <-chan struct{}) (string, error) {
	queued.Add(1)
	promptMu.Lock() // one after another
	defer promptMu.Unlock()
	queued.Add(-1)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for {
		select {
		case <-gone:
			return "", nil
		default:
		}
		answer, err := small(q, gone)
		if answer != answerDetails {
			return answer, err
		}
		if answer, err = large(q, gone); answer != answerBack {
			return answer, err
		}
	}
}

// The windows also end with these.
const (
	answerDetails = "details"
	answerBack    = "back"
)

var queued atomic.Int32 // questions behind the one that shows

func large(q Question, gone <-chan struct{}) (string, error) {
	promptOnce.Do(registerPrompt)
	if promptErr != nil {
		return "", promptErr
	}
	area, dpi := screen()
	px := func(n int) uintptr { return uintptr(n * dpi / 96) }
	const width, height = 760, 580
	w := min(px(width), uintptr(area.right-area.left))
	h := min(px(height), uintptr(area.bottom-area.top))
	x := uintptr(area.left) + (uintptr(area.right-area.left)-w)/2
	y := uintptr(area.top) + (uintptr(area.bottom-area.top)-h)/2
	inst, _, _ := pGetModule.Call(0)

	p := &prompt{q: q}
	const topmost, caption = 0x8, 0x00C80000 // WS_EX_TOPMOST; WS_CAPTION | WS_SYSMENU
	hwnd, _, err := pCreateWindow.Call(topmost, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(u16(q.Title))),
		caption, x, y, w, h, 0, 0, inst, 0)
	if hwnd == 0 {
		return "", errors.New("no window: " + err.Error())
	}
	p.hwnd = hwnd
	font := func(size, weight int, face string) uintptr {
		f, _, _ := pCreateFont.Call(uintptr(-int32(px(size))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16(face))))
		return f
	}
	face := "Segoe UI"
	if Chinese() {
		face = "Microsoft YaHei UI"
	}
	big, normal, strong, mono := font(19, 600, face), font(14, 400, face), font(14, 600, face), font(14, 400, "Consolas")
	defer func() {
		for _, f := range []uintptr{big, normal, strong, mono} {
			pDeleteObject.Call(f)
		}
	}()
	// The inside is a little smaller than the window; take the frame off.
	inW, inH := width-16, height-39
	if int(w) < int(px(width)) || int(h) < int(px(height)) {
		inW, inH = int(w)*96/dpi-16, int(h)*96/dpi-39
	}
	child := func(class, text string, style, ex uintptr, x, y, w, h, id int, f uintptr) uintptr {
		c, _, _ := pCreateWindow.Call(ex, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
			0x50000000|style, px(x), px(y), px(w), px(h), hwnd, uintptr(id), inst, 0)
		pSendMessage.Call(c, wmSetFont, f, 1)
		return c
	}
	const noPrefix, tab, disabled = 0x80, 0x10000, 0x08000000
	child("STATIC", q.Head, noPrefix, 0, 20, 14, inW-40, 28, 0, big)
	fits := (inW - 40) * 2 / 15 // half characters in a line of this font
	noteH := 21 * min(3, rows(q.Note, fits))
	child("STATIC", q.Note, noPrefix, 0, 20, 46, inW-40, noteH, 0, normal)
	top := 46 + noteH + 6
	if len(q.Why) > 0 {
		all := strings.Join(q.Why, "\r\n")
		m := smallWindow{dpi: dpi}
		dc, _, _ := pGetDC.Call(hwnd)
		whyH := min(9*21, m.draw(dc, strong, 0, all, rect{right: int32(px(inW - 40))}, dtWrap|dtMeasure)*96/dpi+2)
		pReleaseDC.Call(hwnd, dc)
		child("STATIC", all, noPrefix, 0, 20, top, inW-40, whyH, 0, strong)
		top += whyH + 8
	}
	// ES_MULTILINE | ES_READONLY | WS_VSCROLL. Without a horizontal scroll long
	// lines wrap, so nothing sits out of sight to the right.
	body := strings.ReplaceAll(q.Body, "\n", "\r\n")
	child("EDIT", body, 0x4|0x800|0x200000|tab, 0x200, 20, top, inW-40, inH-top-92, idText, mono)
	p.left = child("STATIC", "", noPrefix, 0, 20, inH-84, inW-40, 22, 0, normal)
	child("BUTTON", q.Deny, tab|1, 0, 20, inH-50, 130, 34, idDeny, normal)
	right := inW - 20
	for _, b := range []struct {
		text  string
		w, id int
	}{{q.Always, 150, idAlways}, {q.Once, 150, idOnce}} {
		// Each has its place also when another is missing, so that a click
		// out of habit does not land on a button that means something else.
		right -= b.w
		if b.text != "" {
			p.yes = append(p.yes, child("BUTTON", b.text, tab|disabled, 0, right, inH-50, b.w, 34, b.id, normal))
		}
		right -= 10
	}

	promptNow, p.shown = p, time.Now()
	defer func() { promptNow = nil }()
	p.tick()
	pSetTimer.Call(hwnd, 1, 400, 0)
	pShowWindow.Call(hwnd, 5) // SW_SHOW: the user asked for it
	pSetForeground.Call(hwnd)

	over := make(chan struct{})
	defer close(over)
	go func() {
		select {
		case <-gone:
			pPostMessage.Call(hwnd, wmGone, 0, 0)
		case <-over:
		}
	}()
	var m winMsg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if ok, _, _ := pIsDialogMessage.Call(hwnd, uintptr(unsafe.Pointer(&m))); ok != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	return p.answer, nil
}
