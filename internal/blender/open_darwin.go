package blender

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"hub.local/internal/proc"
)

// Installed is the newest Blender in the places where apps usually lie, or
// else one that the Mac knows of.
func Installed(ok func(string) bool) string {
	home, _ := os.UserHomeDir()
	places := []string{"/Applications", filepath.Join(home, "Applications")}
	if p := newest(places, ok); p != "" {
		return p
	}
	out, _ := exec.Command("/usr/bin/mdfind", "kMDItemCFBundleIdentifier == 'org.blenderfoundation.blender'").Output()
	best := ""
	for app := range strings.Lines(string(out)) {
		if p := inApp(strings.TrimSpace(app)); Is(p) && ok(p) && (best == "" || newer(Version(p), Version(best))) {
			best = p
		}
	}
	return best
}

// Opened lists the Blenders that run now.
func Opened() (out []Open) {
	for _, pid := range proc.Pids() {
		if p := proc.Path(pid); strings.EqualFold(filepath.Base(p), program()) && Is(p) {
			out = append(out, Open{PID: pid, Exe: p, File: recent(pid, p)})
		}
	}
	return out
}

// recent is the file that a Blender opened or saved last. Reading the titles
// of windows takes a permission here, but Blender keeps a list with the latest
// file first. One that was written before this Blender started says nothing.
func recent(pid uint32, exe string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	f := filepath.Join(Settings(exe, dir), "config", "recent-files.txt")
	i, err := os.Stat(f)
	if err != nil || i.ModTime().Before(proc.Began(pid)) {
		return ""
	}
	b, _ := os.ReadFile(f)
	first, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSpace(first)
}

var appKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
	return err
})

func app(pid uint32) objc.ID {
	if appKit() != nil {
		return 0
	}
	return objc.ID(objc.GetClass("NSRunningApplication")).Send(objc.RegisterName("runningApplicationWithProcessIdentifier:"), int32(pid))
}

// Leave asks a Blender to quit, as its menu does: it asks the user about work
// that is not saved, and they can still say no.
func Leave(pid uint32) error {
	a := app(pid)
	if a == 0 || !objc.Send[bool](a, objc.RegisterName("terminate")) {
		return errors.New("it did not take the request")
	}
	Front(pid)
	return nil
}

// Front brings the windows of a Blender to the front.
func Front(pid uint32) {
	const all, evenSo = 1, 2 // its windows, and in front of the program in use
	if a := app(pid); a != 0 {
		a.Send(objc.RegisterName("activateWithOptions:"), uint(all|evenSo))
	}
}
