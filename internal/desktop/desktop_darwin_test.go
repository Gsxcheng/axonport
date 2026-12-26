package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The windows need the first thread, so the tests run beside it, with the icon
// in the menu bar.
func TestMain(m *testing.M) {
	quit, code := make(chan struct{}), 1
	Tray(TrayOptions{Status: func(bool) (string, bool) { return "Telegram 没在运行，点开看原因", true }, News: func(bool) string { return "有新版 0.9.0，点开看" },
		SetLoginStart: func(bool) error { return nil }, Open: func() {},
		Ready: func() { go func() { code = m.Run(); close(quit) }() }}, quit)
	os.Exit(code)
}

func sample(until time.Duration) Question {
	return Question{Title: "AxonPort：允许吗？", Head: "Blender · execute_blender_code", Name: "Blender", Wants: "AI 想用它做这件事：", Level: 1, LevelText: "留意", LevelNote: "看一眼再点",
		Do: []string{"把场景存成新文件 house.blend"}, Facts: [][2]string{{"文件", "在「作品」里新建 1 个文件"}, {"联网", "不联网"}, {"注意", "同名的旧文件会被换掉，换掉以后找不回来，除非它在项目文件夹里"}},
		Reason: "AI 说：先存一份，免得丢了", Unproved: "这句是 AI 自己写的，软件没有核对", Hint: "点「始终允许」，以后不再问你：存成新的 .blend 文件", Details: "看完整内容（3 行）", Queue: "还有 %d 个在等",
		Deny: "拒绝", Once: "仅本次允许", Always: "始终允许", Note: "【留意】把场景存成新文件 house.blend", Why: []string{"文件：在「作品」里新建 1 个文件", "联网：不联网"},
		Body: "import bpy\nbpy.ops.wm.save_as_mainfile(filepath='/Users/me/house.blend')\n", Countdown: "还剩 %d 秒，不回答就当拒绝", Until: time.Now().Add(until).UnixMilli()}
}

func shoot(t *testing.T, name string) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		return
	}
	os.MkdirAll(dir, 0o755)
	if out, err := exec.Command("screencapture", "-x", filepath.Join(dir, name+".png")).CombinedOutput(); err != nil {
		t.Log("screencapture:", err, string(out))
	}
}

// button gives the middle of a button on the screen, y going down.
func button(t *testing.T, answer string) (p point) {
	t.Helper()
	do(func() {
		var find func(v objc.ID)
		find = func(v objc.ID) {
			if get[bool](v, "isKindOfClass:", class("NSButton")) && asking.answers[get[int](v, "tag")] == answer {
				b := get[area](v, "bounds")
				in := get[point](v, "convertPoint:toView:", point{x: b.by.w / 2, y: b.by.h / 2}, objc.ID(0))
				f, s := get[area](asking.win, "frame"), get[area](send(send(class("NSScreen"), "screens"), "objectAtIndex:", 0), "frame")
				p = point{x: f.at.x + in.x, y: s.by.h - f.at.y - in.y}
			}
			l := send(v, "subviews")
			for i := range get[int](l, "count") {
				find(send(l, "objectAtIndex:", i))
			}
		}
		find(send(asking.win, "contentView"))
	})
	if p.x == 0 {
		t.Fatal("no button for", answer)
	}
	return p
}

// click does what a mouse does, through the system.
func click(p point) {
	lib, _ := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
	var make func(uintptr, uint32, point, uint32) uintptr
	var post func(uint32, uintptr)
	purego.RegisterLibFunc(&make, lib, "CGEventCreateMouseEvent")
	purego.RegisterLibFunc(&post, lib, "CGEventPost")
	for _, kind := range []uint32{5, 1, 2} { // moved, down, up
		post(0, make(0, kind, p, 0))
		time.Sleep(80 * time.Millisecond)
	}
}

// front says whether this program is the one in front.
func front() bool {
	out, _ := exec.Command("lsappinfo", "front").Output()
	pid, _ := exec.Command("lsappinfo", "info", "-only", "pid", strings.TrimSpace(string(out))).Output()
	return strings.TrimSpace(string(pid)) == fmt.Sprintf(`"pid"=%d`, os.Getpid())
}

func TestPrompt(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("it moves the mouse and types")
	}
	exec.Command("open", "-a", "TextEdit").Run()
	time.Sleep(4 * time.Second)
	shoot(t, "menu-bar")
	ask := func(q Question, gone chan struct{}) chan string {
		out := make(chan string, 1)
		go func() {
			s, err := Prompt(q, gone)
			if err != nil {
				s = err.Error()
			}
			out <- s
		}()
		return out
	}
	open := func() {
		for range 100 {
			up := false
			do(func() { up = asking != nil })
			if up {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("no window")
	}
	wants := func(c chan string, want string) {
		t.Helper()
		select {
		case got := <-c:
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("no answer, want %q", want)
			do(func() { asking.say("") })
			<-c
		}
	}
	c := ask(sample(5*time.Minute), nil)
	open()
	p, soon := button(t, AnswerOnce), false
	click(p) // too early
	do(func() { soon = asking != nil && !asking.ready })
	shoot(t, "small-early")
	time.Sleep(1500 * time.Millisecond)
	shoot(t, "small")
	select {
	case s := <-c:
		if soon { // else this machine was too slow for the test
			t.Fatal("answered by a click that came too early:", s)
		}
		t.Log("the click was late")
		c = ask(sample(time.Minute), nil)
		open()
		time.Sleep(1500 * time.Millisecond)
	default:
	}
	if front() {
		t.Error("it took the front")
	}
	// Keys go to the program in front.
	exec.Command("osascript", "-e", `tell application "System Events" to keystroke return`).Run()
	exec.Command("osascript", "-e", `tell application "System Events" to keystroke " "`).Run()
	time.Sleep(300 * time.Millisecond)
	select {
	case s := <-c:
		t.Fatal("answered by a key:", s)
	default:
	}
	click(button(t, AnswerOnce))
	wants(c, AnswerOnce)
	if front() {
		t.Error("the click took the front")
	}

	q := sample(15 * time.Second)
	q.Level, q.LevelText, q.LevelNote, q.Always = 2, "危险", "想清楚再点", ""
	q.Do = []string{"删除 3 个文件，在你的「文稿」里"}
	c = ask(q, nil)
	open()
	second := ask(sample(time.Minute), nil)
	time.Sleep(1500 * time.Millisecond)
	shoot(t, "small-danger")
	click(button(t, answerDetails))
	time.Sleep(2 * time.Second)
	shoot(t, "large")
	click(button(t, AnswerDeny))
	wants(c, AnswerDeny)
	open()
	time.Sleep(1500 * time.Millisecond)
	click(button(t, AnswerAlways))
	wants(second, AnswerAlways)

	gone := make(chan struct{})
	c = ask(sample(time.Minute), gone)
	open()
	close(gone)
	wants(c, "")
}

func TestLoginStart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if on, can := LoginStart(); on || !can {
		t.Fatal(on, can)
	}
	if err := SetLoginStart(true, []string{"/Applications/A & <B>.app/Contents/MacOS/axonport", "--hidden"}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("plutil", "-extract", "ProgramArguments", "json", "-o", "-", agentFile()).Output(); err != nil || strings.TrimSpace(string(out)) != `["\/Applications\/A & <B>.app\/Contents\/MacOS\/axonport","--hidden"]` {
		t.Error(string(out), err)
	}
	if on, _ := LoginStart(); !on {
		t.Error("not on")
	}
	SetLoginStart(false, nil)
	if on, _ := LoginStart(); on {
		t.Error("still on")
	}
}
