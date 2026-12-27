package desktop

// The windows of the Mac are made through its Objective-C runtime, without a C
// compiler, so that this builds anywhere like the rest of the program.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"structs"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"hub.local/internal/brand"
)

type (
	point struct {
		_    structs.HostLayout
		x, y float64
	}
	size struct {
		_    structs.HostLayout
		w, h float64
	}
	area struct {
		_  structs.HostLayout
		at point
		by size
	}
)

func at(x, y, w, h float64) area { return area{at: point{x: x, y: y}, by: size{w: w, h: h}} }

// Only the first thread may touch windows, and the program starts on it.
func init() { runtime.LockOSThread() }

var sels sync.Map

func sel(name string) objc.SEL {
	if s, ok := sels.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	sels.Store(name, s)
	return s
}

func send(to objc.ID, what string, args ...any) objc.ID { return to.Send(sel(what), args...) }

func get[T any](from objc.ID, what string, args ...any) T {
	return objc.Send[T](from, sel(what), args...)
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func make_(name string) objc.ID { return send(send(class(name), "alloc"), "init") }

func text(s string) objc.ID { return send(class("NSString"), "stringWithUTF8String:", clean(s)) }

// words is the other way round.
func words(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return get[string](s, "UTF8String")
}

func method(name string, f any) objc.MethodDef { return objc.MethodDef{Cmd: sel(name), Fn: f} }

func define(name, from string, methods ...objc.MethodDef) objc.ID {
	c, err := objc.RegisterClass(name, objc.GetClass(from), nil, nil, methods)
	if err != nil {
		panic(name + ": " + err.Error()) // a mistake in this package
	}
	return objc.ID(c)
}

// mac is the application, as the system knows it.
var mac struct {
	app, delegate objc.ID
	mu            sync.Mutex
	todo          []func()
}

var cocoaOnce sync.Once

// cocoa gets it ready, on the first thread.
func cocoa() { cocoaOnce.Do(setUp) }

func setUp() {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Cocoa.framework/Cocoa", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		panic(err)
	}
	mac.app = send(class("NSApplication"), "sharedApplication")
	const accessory = 1 // no icon in the Dock and no menu of its own
	send(mac.app, "setActivationPolicy:", accessory)
	mac.delegate = send(define("AxonPortDelegate", "NSObject",
		method("axonDo:", func(objc.ID, objc.SEL, objc.ID) { work() }),
		method("axonMenu:", func(_ objc.ID, _ objc.SEL, item objc.ID) { chosen(int(get[int](item, "tag"))) }),
		method("applicationShouldHandleReopen:hasVisibleWindows:", func(objc.ID, objc.SEL, objc.ID, bool) bool { chosen(menuOpen); return false }),
		method("applicationShouldTerminate:", func(objc.ID, objc.SEL, objc.ID) uintptr { return leaving() }),
	), "new")
	send(mac.app, "setDelegate:", mac.delegate)
}

func work() {
	mac.mu.Lock()
	todo := mac.todo
	mac.todo = nil
	mac.mu.Unlock()
	for _, f := range todo {
		f()
	}
}

// later runs f on the first thread, also while one of the system's own windows
// waits for the user.
func later(f func()) {
	mac.mu.Lock()
	mac.todo = append(mac.todo, f)
	mac.mu.Unlock()
	send(mac.delegate, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("axonDo:"), objc.ID(0), false)
}

func onFirst() bool { return get[bool](objc.ID(objc.GetClass("NSThread")), "isMainThread") }

// do runs f on the first thread and waits for it.
func do(f func()) {
	if onFirst() {
		cocoa()
		f()
		return
	}
	done := make(chan struct{})
	later(func() { defer close(done); f() })
	<-done
}

// Chinese says whether the Mac is shown in Chinese.
func Chinese() bool {
	l := send(class("NSLocale"), "preferredLanguages")
	return l != 0 && get[int](l, "count") > 0 && strings.HasPrefix(words(send(l, "objectAtIndex:", 0)), "zh")
}

func pick(zh, en string) string {
	if Chinese() {
		return zh
	}
	return en
}

// OpenPage shows the page in the user's usual browser. The address holds a
// ticket, so it does not go through a command line, which others can read.
func OpenPage(url string) error {
	ok := false
	do(func() {
		ok = get[bool](send(class("NSWorkspace"), "sharedWorkspace"), "openURL:", send(class("NSURL"), "URLWithString:", text(url)))
	})
	if !ok {
		return errors.New("no browser")
	}
	return nil
}

func OpenFolder(dir string) error { return exec.Command("/usr/bin/open", dir).Run() }

func LetFront() {}

func Alert(message string) {
	do(func() {
		a := make_("NSAlert")
		send(a, "setMessageText:", text(brand.Name))
		send(a, "setInformativeText:", text(message))
		send(mac.app, "activateIgnoringOtherApps:", true)
		send(a, "runModal")
		send(a, "release")
	})
}

var picking sync.Mutex

// PickFolder has the user choose a folder in a window of the system. An app,
// which is a folder too, may be chosen as well.
func PickFolder(title, start string) (path string, err error) {
	if !picking.TryLock() {
		return "", syscall.EBUSY
	}
	defer picking.Unlock()
	do(func() {
		p := send(class("NSOpenPanel"), "openPanel")
		send(p, "setCanChooseDirectories:", true)
		send(p, "setCanChooseFiles:", true)
		send(p, "setAllowedFileTypes:", send(class("NSArray"), "arrayWithObject:", text("app")))
		send(p, "setCanCreateDirectories:", true)
		send(p, "setMessage:", text(title))
		if start != "" {
			send(p, "setDirectoryURL:", send(class("NSURL"), "fileURLWithPath:", text(start)))
		}
		send(mac.app, "activateIgnoringOtherApps:", true)
		if get[int](p, "runModal") == 1 {
			path = words(send(send(p, "URL"), "path"))
		}
	})
	return path, nil
}

// Misplaced says what is wrong with where the program lies, or nothing. A Mac
// runs what was downloaded from a hidden copy that nobody can write to, until
// the user moves it.
func Misplaced(exe string) string {
	if !strings.Contains(exe, "/AppTranslocation/") && !strings.HasPrefix(exe, "/Volumes/"+brand.Name) {
		return ""
	}
	return pick("先把 "+brand.Name+" 拖进「应用程序」文件夹，再从那里打开。\n\n在现在的位置，它更新不了，也没法开机自动启动。",
		"Drag "+brand.Name+" into the Applications folder first, and open it from there.\n\nWhere it is now it cannot update itself or start at login.")
}

const agent = "io.github.gsxcheng." + brand.ID // also in the app's Info.plist

func agentFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", agent+".plist")
}

func LoginStart() (on, can bool) {
	_, err := os.Stat(agentFile())
	return err == nil, true
}

func SetLoginStart(on bool, command []string) error {
	f := agentFile()
	if !on {
		if err := os.Remove(f); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	args := ""
	for _, a := range command {
		args += "\t\t<string>" + esc.Replace(a) + "</string>\n"
	}
	// A new version is started by the one before it, and goes on alone.
	return os.WriteFile(f, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>`+agent+`</string>
	<key>ProgramArguments</key>
	<array>
`+args+`	</array>
	<key>AssociatedBundleIdentifiers</key>
	<string>`+agent+`</string>
	<key>RunAtLoad</key>
	<true/>
	<key>AbandonProcessGroup</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`), 0o644)
}

// KeepLoginStart points an entry that is there at this copy of the program,
// after the user put it in another folder.
func KeepLoginStart(command []string) error {
	if on, _ := LoginStart(); on {
		return SetLoginStart(true, command)
	}
	return nil
}

func MoveLoginStart(_, _ []string) error { return nil } // there were no earlier builds here
