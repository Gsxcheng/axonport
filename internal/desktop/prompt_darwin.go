package desktop

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
)

// The small window belongs to no program that is in use: it never gets the
// keyboard, so no key that is pressed for another program can answer it.

var promptMu sync.Mutex

// ask is the window that is open; there is one at a time. Only the first
// thread touches it.
type ask struct {
	q       Question
	win     objc.ID
	yes     []func() // make the buttons that allow count
	left    objc.ID  // the seconds
	more    objc.ID  // how many wait
	shown   time.Time
	ready   bool
	answers []string // by the tags of the buttons
	answer  chan string
	left_   func(int64) (string, uint32)
}

var asking *ask

func (a *ask) say(what string) {
	select {
	case a.answer <- what:
	default:
	}
}

var kinds = sync.OnceValue(func() (k struct{ panel, view, button, target objc.ID }) {
	k.panel = define("AxonPortPanel", "NSPanel",
		method("canBecomeKeyWindow", func(objc.ID, objc.SEL) bool { return false }),
		method("canBecomeMainWindow", func(objc.ID, objc.SEL) bool { return false }))
	k.view = define("AxonPortView", "NSView",
		method("isFlipped", func(objc.ID, objc.SEL) bool { return true })) // y goes down, as on Windows
	k.button = define("AxonPortButton", "NSButton",
		method("acceptsFirstMouse:", func(objc.ID, objc.SEL, objc.ID) bool { return true }))
	k.target = send(define("AxonPortAsk", "NSObject",
		method("axonPress:", func(_ objc.ID, _ objc.SEL, b objc.ID) {
			a, tag := asking, get[int](b, "tag")
			if a == nil || tag < 0 || tag >= len(a.answers) {
				return
			}
			if s := a.answers[tag]; a.ready || s != AnswerOnce && s != AnswerAlways {
				a.say(s)
			}
		}),
		method("windowShouldClose:", func(objc.ID, objc.SEL, objc.ID) bool { // of the large one
			if asking != nil {
				asking.say(answerBack)
			}
			return false
		})), "new")
	return k
})

func color(v uint32) objc.ID {
	return send(class("NSColor"), "colorWithSRGBRed:green:blue:alpha:", float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255, 1.0)
}

func styled(s string, font objc.ID, c uint32) objc.ID {
	d := make_("NSMutableDictionary")
	send(d, "setObject:forKey:", font, text("NSFont"))
	send(d, "setObject:forKey:", color(c), text("NSColor"))
	return send(send(class("NSAttributedString"), "alloc"), "initWithString:attributes:", text(s), d)
}

func font(points, weight float64) objc.ID {
	return send(class("NSFont"), "systemFontOfSize:weight:", points, weight)
}

func mono(points, weight float64) objc.ID {
	return send(class("NSFont"), "monospacedSystemFontOfSize:weight:", points, weight)
}

const (
	regular  = 0.0
	semibold = 0.3
	bold     = 0.4
)

// label is a text that nobody can change. It takes at most so many lines, and
// ends with … when there is more.
func label(s string, f objc.ID, c uint32, lines int) objc.ID {
	l := send(class("NSTextField"), "wrappingLabelWithString:", text(s))
	send(l, "setFont:", f)
	send(l, "setTextColor:", color(c))
	send(l, "setSelectable:", false)
	send(l, "setMaximumNumberOfLines:", lines)
	send(send(l, "cell"), "setTruncatesLastVisibleLine:", true)
	return l
}

// high is how high a label gets at a width.
func high(l objc.ID, w float64) float64 {
	return get[size](send(l, "cell"), "cellSizeForBounds:", at(0, 0, w, 10000)).h
}

func wide(s string, f objc.ID) float64 {
	return get[size](send(label(s, f, 0, 1), "cell"), "cellSizeForBounds:", at(0, 0, 10000, 100)).w
}

func box(x, y, w, h, round float64, fill, line uint32, width float64) objc.ID {
	v := send(send(kinds().view, "alloc"), "initWithFrame:", at(x, y, w, h))
	paint(v, round, fill, line, width)
	return v
}

func paint(v objc.ID, round float64, fill, line uint32, width float64) {
	send(v, "setWantsLayer:", true)
	l := send(v, "layer")
	send(l, "setBackgroundColor:", send(color(fill), "CGColor"))
	send(l, "setBorderColor:", send(color(line), "CGColor"))
	send(l, "setBorderWidth:", width)
	send(l, "setCornerRadius:", round)
}

func palette() colors {
	if n := send(send(mac.app, "effectiveAppearance"), "name"); strings.Contains(words(n), "Dark") {
		return dark
	}
	return light
}

// screen is the part of the screen with the mouse that the Dock and the menu
// bar leave free. y goes up there.
func screen() area {
	mouse := get[point](class("NSEvent"), "mouseLocation")
	all := send(class("NSScreen"), "screens")
	for i := range get[int](all, "count") {
		s := send(all, "objectAtIndex:", i)
		if f := get[area](s, "frame"); mouse.x >= f.at.x && mouse.x <= f.at.x+f.by.w && mouse.y >= f.at.y && mouse.y <= f.at.y+f.by.h {
			return get[area](s, "visibleFrame")
		}
	}
	if s := send(class("NSScreen"), "mainScreen"); s != 0 {
		return get[area](s, "visibleFrame")
	}
	return at(0, 0, 1024, 768)
}

// Prompt asks in a small window at the bottom right, above the other windows
// and without taking the keyboard, and waits. The user can go on from it to a
// large one with everything. It returns "" when gone closed first.
func Prompt(q Question, gone <-chan struct{}) (string, error) {
	queued.Add(1)
	promptMu.Lock() // one after another
	defer promptMu.Unlock()
	queued.Add(-1)
	for {
		if answer := show(q, small, gone); answer != answerDetails {
			return answer, nil
		}
		if answer := show(q, large, gone); answer != answerBack {
			return answer, nil
		}
	}
}

func show(q Question, how func(*ask), gone <-chan struct{}) string {
	select {
	case <-gone:
		return ""
	default:
	}
	a := &ask{q: q, answer: make(chan string, 1)}
	do(func() { asking = a; a.shown = time.Now(); how(a); a.tick() })
	defer do(func() {
		asking = nil
		send(a.win, "setDelegate:", objc.ID(0))
		send(a.win, "orderOut:", objc.ID(0))
		send(a.win, "release")
	})
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case s := <-a.answer:
			return s
		case <-gone:
			return ""
		case <-tick.C:
			do(a.tick)
		}
	}
}

func (a *ask) tick() {
	s, c := a.left_(max(0, (a.q.Until-time.Now().UnixMilli())/1000))
	send(a.left, "setStringValue:", text(s))
	send(a.left, "setTextColor:", color(c))
	if a.more != 0 {
		s := ""
		if n := int(queued.Load()); n > 0 {
			s = fmt.Sprintf(a.q.Queue, n)
		}
		send(a.more, "setStringValue:", text(s))
	}
	if !a.ready && time.Since(a.shown) >= guardFor {
		a.ready = true
		for _, f := range a.yes {
			f()
		}
	}
}

func small(a *ask) {
	const wide_ = smallW - 32
	q, c := a.q, palette()
	name, strong, normal, plain, little := font(15, bold), font(15, semibold), font(13, semibold), font(13, regular), font(11.5, regular)
	card := box(0, 0, smallW, 10, 12, c.card, c.line, 2)
	put := func(v objc.ID, x, y, w, h float64) objc.ID {
		send(v, "setFrame:", at(x, y, w, h))
		send(card, "addSubview:", v)
		return v
	}
	// write puts a text at y and says how high it is.
	write := func(s string, f objc.ID, col uint32, x, y, w float64, lines int) float64 {
		l := label(s, f, col, lines)
		h := high(l, w)
		put(l, x, y, w, h)
		return h
	}
	button := func(title string, f objc.ID, answer string, x, y, w, h float64) (b objc.ID, look func(fill, ink, line uint32)) {
		b = send(send(kinds().button, "alloc"), "initWithFrame:", at(x, y, w, h))
		send(b, "setBordered:", false)
		send(b, "setTag:", len(a.answers))
		a.answers = append(a.answers, answer)
		send(b, "setTarget:", kinds().target)
		send(b, "setAction:", sel("axonPress:"))
		send(card, "addSubview:", b)
		return b, func(fill, ink, line uint32) {
			paint(b, 7, fill, line, 2)
			send(b, "setAttributedTitle:", styled(title, f, ink))
		}
	}

	// The face is the socket of the logo, the same on light and dark.
	const plate, ink = 0xfffdf8, 0x17233f
	face := box(16, 14, 32, 32, 7, plate, ink, 2)
	for _, v := range []objc.ID{box(9, 8, 4, 9, 1, ink, ink, 0), box(19, 8, 4, 9, 1, ink, ink, 0), box(13, 20, 6, 6, 3, c.level[q.Level], 0, 0)} {
		send(face, "addSubview:", v)
	}
	send(card, "addSubview:", face)
	put(label(q.Name, name, c.ink, 1), 56, 12, smallW-56-90, 20)
	put(label(q.Wants, little, c.soft, 1), 56, 32, smallW-56-90, 16)
	right := 2 // NSTextAlignmentRight has two values
	if runtime.GOARCH == "amd64" {
		right = 1
	}
	a.left = put(label("0:00", mono(13, semibold), c.soft, 1), smallW-96, 13, 80, 18)
	a.more = put(label("", little, c.soft, 1), smallW-136, 32, 120, 16)
	send(a.left, "setAlignment:", right)
	send(a.more, "setAlignment:", right)
	a.left_ = func(n int64) (string, uint32) {
		col := c.soft
		if n <= 20 {
			col = c.bad
		}
		return fmt.Sprintf("%d:%02d", n/60, n%60), col
	}

	// How much to look out, in a word and in a few.
	y := 58.0
	chip := wide(q.LevelText, normal) + 16
	send(card, "addSubview:", box(16, y, chip, 23, 4, c.level[q.Level], 0, 0))
	put(label(q.LevelText, normal, 0xffffff, 1), 24, y+3, chip-8, 17)
	put(label(q.LevelNote, little, c.soft, 1), 16+chip+9, y+4, wide_-chip-9, 16)
	y += 31
	for _, t := range q.Do {
		y += write(t, strong, c.ink, 16, y, wide_, 3) + 3
	}
	y += 5
	first := 0.0
	for _, f := range q.Facts {
		first = max(first, wide(f[0], plain))
	}
	for _, f := range q.Facts {
		write(f[0], plain, c.soft, 16, y, first+2, 1)
		y += write(f[1], plain, c.ink, 16+first+12, y, wide_-first-12, 3) + 3
	}
	y += 6
	// What the AI says stands apart from what this program found.
	back := box(16, y, wide_, 10, 4, c.tint, 0, 0)
	edge := box(16, y, 4, 10, 2, c.blue, 0, 0)
	send(card, "addSubview:", back)
	send(card, "addSubview:", edge)
	top := y
	y += 7
	if q.Reason != "" {
		y += write(q.Reason, plain, c.ink, 30, y, wide_-24, 3) + 2
	}
	y += write(q.Unproved, little, c.soft, 30, y, wide_-24, 2) + 7
	send(back, "setFrame:", at(16, top, wide_, y-top))
	send(edge, "setFrame:", at(16, top, 4, y-top))
	y += 9
	y += write(q.Hint, little, c.soft, 16, y, wide_, 4) + 6

	d, look := button(q.Details, normal, answerDetails, 14, y, wide(q.Details, normal)+4, 24)
	look(c.card, c.blue, c.card)
	send(d, "setAlignment:", 0)
	y += 32
	const gap = 10
	w := float64(wide_-2*gap) / 3
	_, look = button(q.Deny, normal, AnswerDeny, 16, y, w, 36)
	look(c.card, c.ink, c.line)
	allow := func(title, answer string, x float64, fill, ink uint32) {
		b, look := button(title, normal, answer, x, y, w, 36)
		look(c.paper, c.soft, c.soft)
		send(b, "setEnabled:", false)
		a.yes = append(a.yes, func() { look(fill, ink, c.line); send(b, "setEnabled:", true) })
	}
	fill := c.fill
	if q.Level == 2 {
		fill = c.red
	}
	allow(q.Once, AnswerOnce, 16+w+gap, fill, 0xffffff)
	if q.Always != "" { // its place stays empty without it, so that a habit does not hit another button
		allow(q.Always, AnswerAlways, 16+2*(w+gap), c.card, c.ink)
	}
	h := y + 36 + 16
	send(card, "setFrame:", at(0, 0, smallW, h))

	const shadow, margin = 4, 14
	s := screen()
	const borderless, quietly, buffered = 0, 1 << 7, 2 // NSWindowStyleMaskNonactivatingPanel
	a.win = send(send(kinds().panel, "alloc"), "initWithContentRect:styleMask:backing:defer:",
		at(s.at.x+s.by.w-smallW-shadow-margin, s.at.y+margin, smallW+shadow, h+shadow), uint(borderless|quietly), buffered, false)
	const everywhere = 1<<0 | 1<<4 | 1<<6 | 1<<8 // all spaces, stationary, not in the cycle of windows, above full screen
	const level = 25                             // of the menu bar's own
	send(a.win, "setLevel:", level)
	send(a.win, "setCollectionBehavior:", uint(everywhere))
	send(a.win, "setHidesOnDeactivate:", false)
	send(a.win, "setReleasedWhenClosed:", false)
	send(a.win, "setOpaque:", false)
	send(a.win, "setHasShadow:", false)
	send(a.win, "setBackgroundColor:", send(class("NSColor"), "clearColor"))
	send(a.win, "setTitle:", text(q.Title))
	all := send(send(kinds().view, "alloc"), "initWithFrame:", at(0, 0, smallW+shadow, h+shadow))
	send(all, "addSubview:", box(shadow, shadow, smallW, h, 12, c.shade, 0, 0))
	send(all, "addSubview:", card)
	send(a.win, "setContentView:", all)
	send(a.win, "orderFrontRegardless")
	send(send(class("NSSound"), "soundNamed:", text("Pop")), "play")
}

// large is an ordinary window with all of the code in it.
func large(a *ask) {
	q := a.q
	const w, h = 760.0, 580.0
	const titled, closes, buffered = 1, 2, 2
	a.win = send(send(class("NSPanel"), "alloc"), "initWithContentRect:styleMask:backing:defer:", at(0, 0, w, h), uint(titled|closes), buffered, false)
	send(a.win, "setTitle:", text(q.Title))
	send(a.win, "setReleasedWhenClosed:", false)
	send(a.win, "setHidesOnDeactivate:", false)
	const floating = 3
	send(a.win, "setLevel:", floating)
	send(a.win, "setDelegate:", kinds().target)
	view := send(send(kinds().view, "alloc"), "initWithFrame:", at(0, 0, w, h))
	c := palette()
	put := func(v objc.ID, x, y, w, h float64) objc.ID {
		send(v, "setFrame:", at(x, y, w, h))
		send(view, "addSubview:", v)
		return v
	}
	y := 14.0
	write := func(s string, f objc.ID, lines int) {
		l := label(s, f, c.ink, lines)
		n := high(l, w-40)
		put(l, 20, y, w-40, n)
		y += n + 7
	}
	write(q.Head, font(18, semibold), 1)
	write(q.Note, font(13, regular), 3)
	if len(q.Why) > 0 {
		write(strings.Join(q.Why, "\n"), font(13, semibold), 9)
	}
	scroll := send(class("NSTextView"), "scrollableTextView")
	body := send(scroll, "documentView")
	send(body, "setEditable:", false)
	send(body, "setRichText:", false)
	send(body, "setFont:", mono(12.5, regular))
	send(body, "setString:", text(q.Body))
	put(scroll, 20, y, w-40, h-y-92)
	a.left = put(label("", font(12, regular), c.soft, 1), 20, h-82, w-40, 18)
	a.left_ = func(n int64) (string, uint32) { return fmt.Sprintf(q.Countdown, n), c.soft }
	button := func(title, answer string, x, bw float64) objc.ID {
		b := send(class("NSButton"), "buttonWithTitle:target:action:", text(title), kinds().target, sel("axonPress:"))
		send(b, "setTag:", len(a.answers))
		a.answers = append(a.answers, answer)
		return put(b, x, h-52, bw, 32)
	}
	button(q.Deny, AnswerDeny, 16, 130)
	right := w - 16
	for _, b := range [][2]string{{q.Always, AnswerAlways}, {q.Once, AnswerOnce}} {
		// Each has its place also when another is missing, so that a click
		// out of habit does not land on a button that means something else.
		right -= 150
		if b[0] != "" {
			n := button(b[0], b[1], right, 150)
			send(n, "setEnabled:", false)
			a.yes = append(a.yes, func() { send(n, "setEnabled:", true) })
		}
		right -= 6
	}
	send(a.win, "setContentView:", view)
	send(a.win, "center")
	send(mac.app, "activateIgnoringOtherApps:", true) // the user asked for it
	send(a.win, "makeKeyAndOrderFront:", objc.ID(0))
}
