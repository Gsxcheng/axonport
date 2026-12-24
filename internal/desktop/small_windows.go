package desktop

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The small window draws itself. It has no parts that could hold the keyboard,
// and Windows is told never to make it the active one, so no key that is
// pressed for another program can answer it.

var (
	pBeginPaint   = user32.NewProc("BeginPaint")
	pEndPaint     = user32.NewProc("EndPaint")
	pDrawText     = user32.NewProc("DrawTextW")
	pFillRect     = user32.NewProc("FillRect")
	pInvalidate   = user32.NewProc("InvalidateRect")
	pSetRgn       = user32.NewProc("SetWindowRgn")
	pGetDC        = user32.NewProc("GetDC")
	pReleaseDC    = user32.NewProc("ReleaseDC")
	pTrackMouse   = user32.NewProc("TrackMouseEvent")
	pSetCursor    = user32.NewProc("SetCursor")
	pCompatDC     = gdi32.NewProc("CreateCompatibleDC")
	pCompatBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt       = gdi32.NewProc("BitBlt")
	pDeleteDC     = gdi32.NewProc("DeleteDC")
	pSelect       = gdi32.NewProc("SelectObject")
	pSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pCreatePen    = gdi32.NewProc("CreatePen")
	pRoundRect    = gdi32.NewProc("RoundRect")
	pEllipse      = gdi32.NewProc("Ellipse")
	pSetTextColor = gdi32.NewProc("SetTextColor")
	pRoundRgn     = gdi32.NewProc("CreateRoundRectRgn")
	pCombineRgn   = gdi32.NewProc("CombineRgn")
	smallClass    = u16("AxonPortAsk")
	smallOnce     sync.Once
	smallErr      error
	smallNow      *smallWindow
	hand          uintptr
	shadow        = 4
)

const (
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmSetCursor     = 0x0020
	wmMouseActivate = 0x0021
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmMouseLeave    = 0x02A3
)

// colors are those of the page, see web/style.css.
type colors struct {
	card, paper, ink, soft, line, shade, blue, fill, tint, bad, wrong, red uint32
	level                                                                  [3]uint32 // plain, care, danger
}

func rgb(v uint32) uint32 { return v>>16&0xff | v&0xff00 | v&0xff<<16 }

func palette() colors {
	c := colors{0xffffff, 0xfff8f2, 0x13233b, 0x5d6e85, 0x16161d, 0x16161d, 0x2d5fe8, 0x2d5fe8, 0xe9eefd, 0xc03325, 0xfdeae7, 0xd63b2d, [3]uint32{0x1a8a5c, 0xb87400, 0xd63b2d}}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("AppsUseLightTheme"); err == nil && v == 0 {
			c = colors{0x182238, 0x0f1728, 0xeef1f7, 0x9fadc4, 0x56668a, 0x060a13, 0x7ea0ff, 0x4470f0, 0x223056, 0xff8f83, 0x3c1f20, 0xc8402f, [3]uint32{0x1c8f60, 0xa86a00, 0xc8402f}}
		}
	}
	return c
}

type part struct {
	r      rect
	text   string
	answer string
}

// line is a text in the window, or a box behind texts when it has none.
type line struct {
	r          rect
	text       string
	font       uintptr
	color, box uint32
	flags      uintptr
}

type smallWindow struct {
	q                                 Question
	c                                 colors
	dpi                               int
	hwnd                              uintptr
	w, h                              int // without the shadow
	parts                             []part
	hover, down                       string
	shown                             time.Time
	ready                             bool // the buttons that allow count
	answer                            string
	name, strong, normal, small, mono uintptr
	lines                             []line
	text                              uintptr
}

func (s *smallWindow) px(n int) int { return n * s.dpi / 96 }

// draw writes text into r, or with measure only says how high it is.
func (s *smallWindow) draw(dc, font uintptr, color uint32, text string, r rect, flags uintptr) int {
	pSelect.Call(dc, font)
	pSetTextColor.Call(dc, uintptr(rgb(color)))
	t := windows.StringToUTF16(strings.ReplaceAll(text, "\x00", ""))
	h, _, _ := pDrawText.Call(dc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&r)), flags|0x800) // DT_NOPREFIX
	return int(h)
}

const smallW = 380

const (
	dtCenter  = 0x1
	dtRight   = 0x2
	dtMiddle  = 0x4 | 0x20 // DT_VCENTER | DT_SINGLELINE
	dtWrap    = 0x10
	dtMeasure = 0x400
	dtCut     = 0x8000 | 0x2000 // DT_END_ELLIPSIS | DT_EDITCONTROL: no half lines
)

func (s *smallWindow) box(dc uintptr, r rect, round int, fill, line uint32, width int) {
	b, _, _ := pSolidBrush.Call(uintptr(rgb(fill)))
	p, _, _ := pCreatePen.Call(6, uintptr(width), uintptr(rgb(line))) // PS_INSIDEFRAME
	ob, _, _ := pSelect.Call(dc, b)
	op, _, _ := pSelect.Call(dc, p)
	pRoundRect.Call(dc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom), uintptr(round), uintptr(round))
	pSelect.Call(dc, ob)
	pSelect.Call(dc, op)
	pDeleteObject.Call(b)
	pDeleteObject.Call(p)
}

func (s *smallWindow) rect(x, y, w, h int) rect {
	return rect{int32(s.px(x)), int32(s.px(y)), int32(s.px(x + w)), int32(s.px(y + h))}
}

// face is the socket of the logo, 32 wide, and the same on light and dark.
func (s *smallWindow) face(dc uintptr, x, y int) {
	const plate, ink = 0xfffdf8, 0x17233f
	s.box(dc, s.rect(x, y, 32, 32), s.px(14), plate, ink, max(2, s.px(2)))
	s.box(dc, s.rect(x+9, y+8, 4, 9), s.px(2), ink, ink, 1)
	s.box(dc, s.rect(x+19, y+8, 4, 9), s.px(2), ink, ink, 1)
	b, _, _ := pSolidBrush.Call(uintptr(rgb(s.c.level[s.q.Level])))
	p, _, _ := pCreatePen.Call(5, 0, 0) // PS_NULL
	pSelect.Call(dc, b)
	pSelect.Call(dc, p)
	r := s.rect(x+13, y+20, 7, 7)
	pEllipse.Call(dc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom))
	white, _, _ := pSolidBrush.Call(0)
	pSelect.Call(dc, white)
	pDeleteObject.Call(b)
	pDeleteObject.Call(p)
	pDeleteObject.Call(white)
}

func (s *smallWindow) layout() {
	dc, _, _ := pGetDC.Call(s.hwnd)
	defer pReleaseDC.Call(s.hwnd, dc)
	const wide = smallW - 32
	c := s.c
	back := func(n int) int { return (n*96 + s.dpi - 1) / s.dpi }
	// put writes text at y, at most so many lines of it, and says how high it is.
	put := func(font uintptr, color uint32, text string, x, y, w, most int) int {
		one := s.draw(dc, font, 0, "国Ay", s.rect(0, 0, w, 900), dtWrap|dtMeasure)
		h := back(min(most*one, s.draw(dc, font, 0, text, s.rect(0, 0, w, 900), dtWrap|dtMeasure)))
		s.lines = append(s.lines, line{r: s.rect(x, y, w, h+1), text: text, font: font, color: color, flags: dtWrap | dtCut})
		return h
	}

	// How much to look out, in a word and in a few.
	y := 58
	chip := back(s.width(dc, s.normal, s.q.LevelText)) + 18
	s.lines = append(s.lines, line{r: s.rect(16, y, chip, 23), box: c.level[s.q.Level]},
		line{r: s.rect(16, y, chip, 23), text: s.q.LevelText, font: s.normal, color: 0xffffff, flags: dtMiddle | dtCenter},
		line{r: s.rect(16+chip+9, y, wide-chip-9, 23), text: s.q.LevelNote, font: s.small, color: c.soft, flags: dtMiddle | 0x8000})
	y += 31
	for _, t := range s.q.Do {
		y += put(s.strong, c.ink, t, 16, y, wide, 3) + 3
	}
	y += 5
	label := 0
	for _, f := range s.q.Facts {
		label = max(label, back(s.width(dc, s.text, f[0])))
	}
	for _, f := range s.q.Facts {
		put(s.text, c.soft, f[0], 16, y, label+2, 1)
		y += put(s.text, c.ink, f[1], 16+label+12, y, wide-label-12, 3) + 3
	}
	y += 6
	// What the AI says stands apart from what this program found.
	at, top := len(s.lines), y
	s.lines = append(s.lines, line{}, line{})
	y += 7
	if s.q.Reason != "" {
		y += put(s.text, c.ink, s.q.Reason, 30, y, wide-24, 3) + 2
	}
	y += put(s.small, c.soft, s.q.Unproved, 30, y, wide-24, 2) + 7
	s.lines[at], s.lines[at+1] = line{r: s.rect(16, top, wide, y-top), box: c.tint}, line{r: s.rect(16, top, 4, y-top), box: c.blue}
	y += 9
	y += put(s.small, c.soft, s.q.Hint, 16, y, wide, 4) + 6

	s.parts = append(s.parts, part{s.rect(12, y, 190, 24), s.q.Details, answerDetails})
	y += 32
	const gap = 10
	bw := (wide - 2*gap) / 3
	s.parts = append(s.parts, part{s.rect(16, y, bw, 36), s.q.Deny, AnswerDeny}, part{s.rect(16+bw+gap, y, bw, 36), s.q.Once, AnswerOnce})
	if s.q.Always != "" { // its place stays empty without it, so that a habit does not hit another button
		s.parts = append(s.parts, part{s.rect(16+2*(bw+gap), y, bw, 36), s.q.Always, AnswerAlways})
	}
	s.w, s.h = s.px(smallW), s.px(y+36+16)
}

// width is how wide a text is on one line.
func (s *smallWindow) width(dc, font uintptr, text string) int {
	pSelect.Call(dc, font)
	t := windows.StringToUTF16(strings.ReplaceAll(text, "\x00", ""))
	var r rect
	pDrawText.Call(dc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&r)), dtMiddle|dtMeasure|0x800)
	return int(r.right - r.left)
}

func (s *smallWindow) paint(dc uintptr) {
	c := s.c
	full := rect{0, 0, int32(s.w + s.px(shadow)), int32(s.h + s.px(shadow))}
	b, _, _ := pSolidBrush.Call(uintptr(rgb(c.shade)))
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&full)), b)
	pDeleteObject.Call(b)
	pSetBkMode.Call(dc, 1)
	s.box(dc, rect{0, 0, int32(s.w), int32(s.h)}, s.px(12), c.card, c.line, max(2, s.px(2)))

	s.face(dc, 16, 14)
	s.draw(dc, s.name, c.ink, s.q.Name, s.rect(58, 11, smallW-58-90, 21), dtMiddle|0x8000)
	s.draw(dc, s.small, c.soft, s.q.Wants, s.rect(58, 31, smallW-58-90, 18), dtMiddle|0x8000)
	left := max(0, (s.q.Until-time.Now().UnixMilli())/1000)
	col := c.soft
	if left <= 20 {
		col = c.bad
	}
	s.draw(dc, s.mono, col, fmt.Sprintf("%d:%02d", left/60, left%60), s.rect(smallW-96, 11, 80, 21), dtMiddle|dtRight|0x100)
	if n := int(queued.Load()); n > 0 {
		s.draw(dc, s.small, c.soft, fmt.Sprintf(s.q.Queue, n), s.rect(smallW-126, 31, 110, 18), dtMiddle|dtRight|0x100)
	}

	for _, l := range s.lines {
		if l.text != "" {
			s.draw(dc, l.font, l.color, l.text, l.r, l.flags)
		} else {
			s.box(dc, l.r, s.px(5), l.box, l.box, 1)
		}
	}

	for _, p := range s.parts {
		on, down := s.hover == p.answer, s.down == p.answer
		if p.answer == answerDetails {
			t := c.blue
			if on {
				t = c.ink
			}
			q := p.r
			q.left += int32(s.px(4))
			s.draw(dc, s.normal, t, p.text, q, dtMiddle)
			continue
		}
		fill, ink, line := c.card, c.ink, c.line
		if p.answer == AnswerOnce {
			fill, ink = c.fill, 0xffffff
			if s.q.Level == 2 {
				fill = c.red
			}
		} else if on {
			fill = c.tint
		}
		if p.answer != AnswerDeny && !s.ready {
			fill, ink, line = c.paper, c.soft, c.soft
		}
		if down {
			p.r.left, p.r.top, p.r.right, p.r.bottom = p.r.left+1, p.r.top+1, p.r.right+1, p.r.bottom+1
		}
		s.box(dc, p.r, s.px(11), fill, line, max(1, s.px(2)))
		s.draw(dc, s.normal, ink, p.text, p.r, dtMiddle|dtCenter)
	}
}

func (s *smallWindow) at(l uintptr) string {
	x, y := int32(int16(l)), int32(int16(l>>16))
	for _, p := range s.parts {
		if x >= p.r.left && x < p.r.right && y >= p.r.top && y < p.r.bottom {
			if (p.answer == AnswerOnce || p.answer == AnswerAlways) && !s.ready {
				return ""
			}
			return p.answer
		}
	}
	return ""
}

func (s *smallWindow) again() { pInvalidate.Call(s.hwnd, 0, 0) }

func smallProc(hwnd, msg, w, l uintptr) uintptr {
	if s := smallNow; s != nil {
		s.hwnd = hwnd
		switch uint32(msg) {
		case wmMouseActivate:
			return 3 // MA_NOACTIVATE
		case wmEraseBkgnd:
			return 1
		case wmPaint:
			var ps struct {
				dc     uintptr
				_      int32
				_      rect
				_, _   int32
				unused [32]byte
			}
			dc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			fw, fh := uintptr(s.w+s.px(shadow)), uintptr(s.h+s.px(shadow))
			mem, _, _ := pCompatDC.Call(dc)
			bmp, _, _ := pCompatBitmap.Call(dc, fw, fh)
			old, _, _ := pSelect.Call(mem, bmp)
			s.paint(mem)
			pBitBlt.Call(dc, 0, 0, fw, fh, mem, 0, 0, 0x00CC0020)
			pSelect.Call(mem, old)
			pDeleteObject.Call(bmp)
			pDeleteDC.Call(mem)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return 0
		case wmSetCursor:
			c := arrow
			if s.hover != "" {
				c = hand
			}
			pSetCursor.Call(c)
			return 1
		case wmMouseMove:
			if h := s.at(l); h != s.hover {
				s.hover = h
				s.again()
			}
			track := struct {
				size, flags uint32
				hwnd        uintptr
				time        uint32
			}{flags: 2, hwnd: hwnd} // TME_LEAVE
			track.size = uint32(unsafe.Sizeof(track))
			pTrackMouse.Call(uintptr(unsafe.Pointer(&track)))
			return 0
		case wmMouseLeave:
			s.hover, s.down = "", ""
			s.again()
			return 0
		case wmLButtonDown:
			s.down = s.at(l)
			s.again()
			return 0
		case wmLButtonUp: // both halves of the click have to be on the same button
			a := s.at(l)
			ok := a != "" && a == s.down
			s.down = ""
			s.again()
			if ok {
				s.answer = a
				pDestroyWindow.Call(hwnd)
			}
			return 0
		case wmTimer:
			s.ready = time.Since(s.shown) >= guardFor
			s.again()
			return 0
		case wmClose:
			return 0 // it ends with an answer
		case wmGone:
			pDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			pPostQuit.Call(0)
			return 0
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, w, l)
	return r
}

func registerSmall() {
	inst, _, _ := pGetModule.Call(0)
	arrow, _, _ = pLoadCursor.Call(0, 32512)
	hand, _, _ = pLoadCursor.Call(0, 32649)
	c := wndClass{proc: syscall.NewCallback(smallProc), instance: inst, cursor: arrow, name: smallClass}
	c.size = uint32(unsafe.Sizeof(c))
	if r, _, err := pRegisterClass.Call(uintptr(unsafe.Pointer(&c))); r == 0 {
		smallErr = err
	}
}

// small shows the question and waits for an answer, or for answerDetails.
func small(q Question, gone <-chan struct{}) (string, error) {
	smallOnce.Do(registerSmall)
	if smallErr != nil {
		return "", smallErr
	}
	area, dpi := screen()
	s := &smallWindow{q: q, c: palette(), dpi: dpi}
	inst, _, _ := pGetModule.Call(0)
	const popup = 0x80000000
	const never, topmost, tool = 0x08000000, 0x8, 0x80 // WS_EX_NOACTIVATE, not in the taskbar
	hwnd, _, err := pCreateWindow.Call(never|topmost|tool, uintptr(unsafe.Pointer(smallClass)), uintptr(unsafe.Pointer(u16(q.Title))),
		popup, uintptr(area.left), uintptr(area.top), 10, 10, 0, 0, inst, 0)
	if hwnd == 0 {
		return "", errors.New("no window: " + err.Error())
	}
	s.hwnd = hwnd
	face := "Segoe UI"
	if Chinese() {
		face = "Microsoft YaHei UI"
	}
	font := func(size, weight int, face string) uintptr {
		f, _, _ := pCreateFont.Call(uintptr(-int32(s.px(size))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16(face))))
		return f
	}
	s.name, s.strong, s.normal, s.small, s.mono, s.text = font(16, 700, face), font(16, 700, face), font(14, 600, face), font(12, 400, face), font(14, 600, "Consolas"), font(13, 400, face)
	defer func() {
		for _, f := range []uintptr{s.name, s.strong, s.normal, s.small, s.mono, s.text} {
			pDeleteObject.Call(f)
		}
	}()
	s.layout()
	sh, margin := s.px(shadow), s.px(14)
	x, y := max(int(area.left), int(area.right)-s.w-sh-margin), max(int(area.top), int(area.bottom)-s.h-sh-margin)
	pMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(s.w+sh), uintptr(s.h+sh), 0)
	round := uintptr(s.px(12))
	whole, _, _ := pRoundRgn.Call(0, 0, uintptr(s.w+1), uintptr(s.h+1), round, round)
	below, _, _ := pRoundRgn.Call(uintptr(sh), uintptr(sh), uintptr(s.w+sh+1), uintptr(s.h+sh+1), round, round)
	pCombineRgn.Call(whole, whole, below, 2) // RGN_OR
	pDeleteObject.Call(below)
	pSetRgn.Call(hwnd, whole, 0) // which owns it from here on

	smallNow, s.shown = s, time.Now()
	defer func() { smallNow = nil }()
	pSetTimer.Call(hwnd, 1, 250, 0)
	pShowWindow.Call(hwnd, 4) // SW_SHOWNOACTIVATE
	pMessageBeep.Call(0x40)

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
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	return s.answer, nil
}
