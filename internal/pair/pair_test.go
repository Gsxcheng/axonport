package pair

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

type two struct {
	helper *Helper
	main   *Self
	addr   string
	folder string // the helper's
	here   string // the main computer's project folder
}

func setUp(t *testing.T, answer func(*Helper, Asking)) *two {
	dir := t.TempDir()
	hs, err := LoadSelf(filepath.Join(dir, "h"))
	if err != nil {
		t.Fatal(err)
	}
	ms, err := LoadSelf(filepath.Join(dir, "m"))
	if err != nil {
		t.Fatal(err)
	}
	book, err := OpenBook(filepath.Join(dir, "h"))
	if err != nil {
		t.Fatal(err)
	}
	folder, here := filepath.Join(dir, "work"), filepath.Join(dir, "here")
	os.MkdirAll(folder, 0o755)
	os.MkdirAll(here, 0o755)
	book.SetHelper(func(s *Settings) { s.Folder = folder })
	h := &Helper{Self: hs, Book: book, Name: "helper-pc", Version: "test",
		Jobs: NewJobs(Runner{Folder: folder, Temp: filepath.Join(dir, "tmp"), Logs: filepath.Join(dir, "logs")})}
	h.Asked = func(a Asking) { go answer(h, a) }
	port := freePort(t)
	if err := h.Listen(port); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return &two{helper: h, main: ms, addr: "127.0.0.1:" + itoa(port), folder: folder, here: here}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func yes(h *Helper, a Asking) { h.Answer(a.ID, true) }

func TestPairAndWork(t *testing.T) {
	x := setUp(t, yes)
	ctx := context.Background()
	if _, err := PairWith(ctx, x.main, x.addr, "000000", "main-pc"); err == nil {
		t.Fatal("paired without a window")
	}
	w := x.helper.Open()
	p, err := PairWith(ctx, x.main, x.addr, w.Code[:3]+" "+w.Code[3:], "main-pc")
	if err != nil {
		t.Fatal(err)
	}
	if p.FP != x.helper.Self.FP || p.Name != "helper-pc" {
		t.Fatalf("%+v", p)
	}
	if m := x.helper.Book.Mains(); len(m) != 1 || m[0].FP != x.main.FP || m[0].Name != "main-pc" {
		t.Fatalf("%+v", m)
	}
	if x.helper.Code() != nil {
		t.Fatal("the code is still there")
	}
	l, err := Open(ctx, x.main, p, func() (string, error) { return x.here, nil }, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	call := func(name string, args map[string]any) (string, bool) {
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": args})
		r, err := l.Call(ctx, "tools/call", params, nil)
		if err != nil || r.Error != nil {
			t.Fatalf("%s: %v %s", name, err, r.Error)
		}
		var res struct {
			Content []struct{ Text string }
			IsError bool
		}
		json.Unmarshal(r.Result, &res)
		return res.Content[0].Text, res.IsError
	}
	os.MkdirAll(filepath.Join(x.here, "scene", "tex"), 0o755)
	os.WriteFile(filepath.Join(x.here, "scene", "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(x.here, "scene", "tex", "b.txt"), []byte("world"), 0o644)
	if s, bad := call(ToolSend, map[string]any{"paths": []any{"scene"}}); bad {
		t.Fatal(s)
	}
	if b, _ := os.ReadFile(filepath.Join(x.folder, "scene", "tex", "b.txt")); string(b) != "world" {
		t.Fatalf("sent %q", b)
	}
	cmd := "cat scene/a.txt scene/tex/b.txt > out.txt && echo made"
	if runtime.GOOS == "windows" {
		cmd = "type scene\\a.txt scene\\tex\\b.txt > out.txt && echo made"
	}
	s, bad := call(ToolRun, map[string]any{"command": cmd})
	if bad || !strings.Contains(s, "made") || !strings.Contains(s, `"done"`) {
		t.Fatal(s)
	}
	if s, bad := call(ToolFetch, map[string]any{"paths": []any{"out.txt"}}); bad {
		t.Fatal(s)
	}
	call(ToolFetch, map[string]any{"paths": []any{"out.txt"}})
	if _, err := os.Stat(filepath.Join(x.here, "out (2).txt")); err != nil {
		t.Fatal("the second copy replaced the first")
	}
	if s, bad := call(ToolSend, map[string]any{"paths": []any{"../x"}}); !bad {
		t.Fatal(s)
	}
	if s, bad := call(ToolFetch, map[string]any{"paths": []any{"/etc/passwd"}}); !bad {
		t.Fatal(s)
	}
	sleep := "sleep 30"
	if runtime.GOOS == "windows" {
		sleep = "ping -n 30 127.0.0.1"
	}
	s, _ = call(ToolRun, map[string]any{"command": sleep, "wait_seconds": 1})
	var st struct{ Job Job }
	json.Unmarshal([]byte(s), &st)
	if st.Job.State != "running" {
		t.Fatal(s)
	}
	if n := x.helper.Jobs.StopAll(); n != 1 {
		t.Fatal(n)
	}
	j, _ := x.helper.Jobs.Get(st.Job.ID)
	if j.State != "stopped" {
		t.Fatalf("%+v", j)
	}
	// Cut off: it no longer knows us.
	if err := Forget(ctx, x.main, p); err != nil {
		t.Fatal(err)
	}
	if _, err := l.post(ctx, "ping", json.RawMessage(`{}`)); err == nil {
		t.Fatal("still known after forgetting")
	}
}

func TestWrongCodes(t *testing.T) {
	x := setUp(t, yes)
	w := x.helper.Open()
	wrong := "123456"
	if wrong == w.Code {
		wrong = "654321"
	}
	for i := 0; i < maxTries; i++ {
		_, err := PairWith(context.Background(), x.main, x.addr, wrong, "m")
		var r *Refusal
		if !errors.As(err, &r) || r.Why != "code" {
			t.Fatal(err)
		}
	}
	if _, err := PairWith(context.Background(), x.main, x.addr, w.Code, "m"); err == nil {
		t.Fatal("the code still works after too many wrong ones")
	}
}

func TestNo(t *testing.T) {
	x := setUp(t, func(h *Helper, a Asking) { h.Answer(a.ID, false) })
	w := x.helper.Open()
	_, err := PairWith(context.Background(), x.main, x.addr, w.Code, "m")
	var r *Refusal
	if !errors.As(err, &r) || r.Why != "refused" || len(x.helper.Book.Mains()) != 0 {
		t.Fatal(err)
	}
}

func TestOtherKey(t *testing.T) {
	x := setUp(t, yes)
	w := x.helper.Open()
	p, err := PairWith(context.Background(), x.main, x.addr, w.Code, "m")
	if err != nil {
		t.Fatal(err)
	}
	p.FP = strings.Repeat("0", 64) // as if another computer took its address
	if _, err := Open(context.Background(), x.main, p, func() (string, error) { return x.here, nil }, "t"); err == nil {
		t.Fatal("talked to a computer with another key")
	}
	stranger, _ := LoadSelf(t.TempDir())
	p.FP = x.helper.Self.FP
	if _, err := Open(context.Background(), stranger, p, func() (string, error) { return x.here, nil }, "t"); err == nil {
		t.Fatal("the helper served a computer it does not know")
	}
}

func TestNear(t *testing.T) {
	for addr, want := range map[string]bool{"127.0.0.1:1": true, "192.168.1.5:9": true, "10.0.0.2": true, "100.101.1.2:3": true,
		"[fe80::1]:4": true, "[fd7a:115c:a1e0::1]:5": true, "8.8.8.8:5": false, "[2001:4860::1]:2": false, "100.128.0.1:1": false, "x": false} {
		if Near(addr) != want {
			t.Error(addr)
		}
	}
}

func TestInside(t *testing.T) {
	for p, ok := range map[string]bool{"a/b": true, "": true, "a\\b": true, "../a": false, "a/../../b": false, "/etc": false, "C:\\x": false, "c:x": false} {
		if _, err := inside(p); (err == nil) != ok {
			t.Error(p)
		}
	}
	_ = time.Second
}
