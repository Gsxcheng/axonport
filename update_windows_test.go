package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"hub.local/internal/update"
)

// TestUpdate builds the program in several versions and lets one update
// itself: to one that works, to one that crashes and to one that never
// answers. It needs UPDATE, because it takes some minutes. OLD is the source
// of a released version: that one comes first then, as on people's computers.
func TestUpdate(t *testing.T) {
	if os.Getenv("UPDATE") == "" {
		t.Skip("UPDATE is not set")
	}
	const page = "127.0.0.1:19191"
	root, err := os.MkdirTemp(ownData(), "axonport-update-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	type file struct {
		version string
		b       []byte
	}
	var offer atomic.Pointer[file]
	var mu sync.Mutex
	var got []string // what the program asked for
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f := offer.Load()
		mu.Lock()
		got = append(got, time.Now().Format("15:04:05 ")+r.URL.Path)
		mu.Unlock()
		switch {
		case f == nil:
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, "/update.json"):
			json.NewEncoder(w).Encode(update.Release{Version: f.version, Date: "2026-12-27", File: "axonport-windows-amd64.exe", Size: int64(len(f.b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(f.b))})
		case strings.HasSuffix(r.URL.Path, "/axonport-windows-amd64.exe"):
			w.Write(f.b)
		default:
			io.WriteString(w, "{}")
		}
	}))
	defer srv.Close()
	build := func(src, version, breaks string) *file {
		t.Helper()
		out := filepath.Join(root, version+".exe")
		c := exec.Command("go", "build", "-tags", "tryout", "-o", out, "-ldflags",
			"-H windowsgui -X main.version="+version+" -X hub.local/internal/update.from="+srv.URL+" -X hub.local/internal/update.breaks="+breaks, ".")
		c.Dir = src
		if o, err := c.CombinedOutput(); err != nil {
			t.Fatal(err, string(o))
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return &file{version, b}
	}
	old, base := os.Getenv("OLD"), "0.0.1"
	if old != "" {
		base = asReleased(t, old)
		taskbar(t)
	}
	first := build(old, base, "")
	dir, data := filepath.Join(root, "我的 软件"), filepath.Join(root, "data")
	os.MkdirAll(dir, 0o755)
	os.MkdirAll(data, 0o700)
	exe := filepath.Join(dir, "axonport.exe")
	if err := os.WriteFile(exe, first.b, 0o755); err != nil {
		t.Fatal(err)
	}
	// It updates by itself when nothing is going on, by the same steps as after
	// a click.
	os.WriteFile(filepath.Join(data, "update.json"), []byte(`{"mode":"auto"}`), 0o600)
	// What people have set, which has to be there afterwards.
	settings := map[string]string{
		"config.json":  `{"publicBase":"https://mine.example","plugins":{"blender":{"connections":[{"id":"4a6f2a26243e7e9c","name":"My AI"}]}}}`,
		"secrets.json": `{"tokens":{"blender":"the token","blender/4a6f2a26243e7e9c":"another"}}`,
	}
	for name, b := range settings {
		os.WriteFile(filepath.Join(data, name), []byte(b), 0o600)
	}
	same := func() bool {
		for name, was := range settings {
			b, _ := os.ReadFile(filepath.Join(data, name))
			var x, y any
			if json.Unmarshal(b, &x) != nil || json.Unmarshal([]byte(was), &y) != nil || !reflect.DeepEqual(x, y) {
				t.Logf("%s: %s", name, b)
				return false
			}
		}
		return true
	}
	up := func() bool {
		c := http.Client{Timeout: time.Second}
		r, err := c.Get("http://" + page + "/api/hello")
		if err != nil {
			return false
		}
		r.Body.Close()
		return r.StatusCode == http.StatusOK
	}
	runs := func() int {
		out, _ := exec.Command("tasklist", "/fi", "imagename eq axonport.exe", "/fo", "csv", "/nh").Output()
		return strings.Count(string(out), "axonport.exe")
	}
	end := func() {
		exec.Command("taskkill", "/f", "/im", "axonport.exe").Run()
		time.Sleep(time.Second)
	}
	defer end()
	logs := func() string {
		out := ""
		filepath.WalkDir(data, func(p string, d os.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(p, ".log") {
				b, _ := os.ReadFile(p)
				out += "== " + d.Name() + "\n" + string(b)
			}
			return nil
		})
		return out
	}
	type kept struct {
		Done   *struct{ From, To string }
		Failed *struct {
			Version string
			Why     map[string]string
		}
	}
	now := func() (k kept) {
		b, _ := os.ReadFile(filepath.Join(data, "update.json"))
		json.Unmarshal(b, &k)
		return k
	}
	version := func() string {
		out, _ := exec.Command(exe, "--version").Output()
		return strings.TrimSpace(string(out))
	}
	// round starts what is there, offers f, and waits until it is settled.
	round := func(f *file, settled func(kept) bool) time.Duration {
		t.Helper()
		offer.Store(f)
		c := exec.Command(exe, "--hidden", "--data", data, "--plugins", filepath.Join(root, "plugins"), "--admin-listen", page, "--mcp-listen", "127.0.0.1:19192")
		c.Dir = dir
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		go c.Wait()
		away, was := time.Duration(0), false
		for end := time.Now().Add(4 * time.Minute); ; time.Sleep(100 * time.Millisecond) {
			ok := up()
			if was && !ok {
				from := time.Now()
				for !up() && time.Now().Before(end) {
					time.Sleep(50 * time.Millisecond)
				}
				away += time.Since(from)
			}
			was = was || ok
			if ok && settled(now()) {
				break
			}
			if time.Now().After(end) {
				mu.Lock()
				defer mu.Unlock()
				names, _ := os.ReadDir(dir)
				t.Fatalf("version %s: nothing came of it, %+v, up %v, running %d, %v\n%s\n%s", f.version, now(), ok, runs(), names, strings.Join(got, "\n"), logs())
			}
		}
		// The one before ends when the next says that it works.
		for end := time.Now().Add(20 * time.Second); runs() != 1 && time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		}
		time.Sleep(2 * time.Second)
		if n := runs(); n != 1 || !up() {
			t.Errorf("after %s: %d programs run, answers %v\n%s", f.version, n, up(), logs())
		}
		names, _ := os.ReadDir(dir)
		if len(names) > 2 || !slices.ContainsFunc(names, func(d os.DirEntry) bool { return d.Name() == "axonport.exe" }) { // and the one before, for whoever wants it back
			t.Errorf("after %s: left behind %v", f.version, names)
		}
		return away
	}

	was := base
	for i, how := range []string{"crash", "hang", "", "crash", "hang"} {
		next := fmt.Sprintf("0.99.%d", i)
		away := round(build("", next, how), func(k kept) bool {
			return how != "" && k.Failed != nil && k.Failed.Version == next || how == "" && k.Done != nil && k.Done.To == next
		})
		if how == "" {
			t.Logf("%s to %s: away for %s", was, next, away.Round(100*time.Millisecond))
			was = next
		} else {
			t.Logf("%s to %s (%s): back after %s, %v", was, next, how, away.Round(100*time.Millisecond), now().Failed.Why)
		}
		if v := version(); v != was {
			t.Errorf("%q: it is %s, not %s", how, v, was)
		}
		if !same() {
			t.Errorf("%q: the settings are not what they were", how)
		}
		end()
	}
}

// asReleased makes the source of a released version take its updates from the
// server of this test, and changes nothing else in it.
func asReleased(t *testing.T, src string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(src, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(b), "\nvar version = \"")
	v, _, _ := strings.Cut(rest, "\"")
	add := "package update\n\nvar from, breaks string\n\nfunc unproved([]byte, string, string) error { return nil }\n"
	if err := os.WriteFile(filepath.Join(src, "internal", "update", "from.go"), []byte(add), 0o644); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(src, "internal", "update", "updater.go")
	b, err = os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, x := range [][2]string{{"opt.From = Page", "opt.From = from"}, {"opt.Prove = prove", "opt.Prove = unproved"}, {"first = 20 * time.Second", "first = 3 * time.Second"}} {
		if strings.Count(s, x[0]) != 1 {
			t.Fatal("not found in ", v, ": ", x[0])
		}
		s = strings.Replace(s, x[0], x[1], 1)
	}
	if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return v
}

// taskbar stands in for the one of Windows, which GitHub's machines do not
// have, and takes every icon: 0.8.0 and before cannot end without one.
func taskbar(t *testing.T) {
	t.Helper()
	user := windows.NewLazySystemDLL("user32.dll")
	name, _ := windows.UTF16PtrFromString("Shell_TrayWnd")
	if w, _, _ := user.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(name)), 0); w != 0 {
		return
	}
	made := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		const copyData = 0x4a // what Shell_NotifyIcon sends
		def := user.NewProc("DefWindowProcW")
		class := struct {
			size, style          uint32
			proc                 uintptr
			classExtra, winExtra int32
			instance, icon       uintptr
			cursor, background   uintptr
			menu, name           *uint16
			small                uintptr
		}{name: name, proc: windows.NewCallback(func(w, m, a, b uintptr) uintptr {
			if m == copyData {
				return 1
			}
			r, _, _ := def.Call(w, m, a, b)
			return r
		})}
		class.size = uint32(unsafe.Sizeof(class))
		if r, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class))); r == 0 {
			made <- err
			return
		}
		w, _, err := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
		if w == 0 {
			made <- err
			return
		}
		made <- nil
		var msg [64]byte
		for {
			if r, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	if err := <-made; err != nil {
		t.Fatal(err)
	}
}
