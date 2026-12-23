package hub

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"hub.local/internal/plugin"
	"hub.local/internal/review"
)

// automatic adds a plugin whose tool danger_delete takes code in "text".
func (r *rig) automatic(id string) string {
	r.Helper()
	r.add(id, func(m *plugin.Manifest) {
		m.Access = []plugin.Rule{
			{Tools: []string{"danger_delete"}, Level: plugin.Auto, Code: "text", Claims: []string{"why"}},
			{Tools: []string{"echo"}, Level: plugin.Allow, Only: []string{"text"}},
		}
	})
	r.start(id)
	r.wait(id, Running)
	return r.token(id)
}

// ranBy waits for the log, which comes after the answer.
func (r *rig) ranBy(n int) {
	for end := time.Now().Add(5 * time.Second); r.ran("a") < n && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
}

func (r *rig) lastCall() Entry { return r.h.Calls()[0] }

func TestAuto(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.h.opt.AskTimeout = 10 * time.Second
	tok := r.automatic("a")
	done := 0 // calls that have reached the server
	send := func(args string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"danger_delete","arguments":` + args + `}}`
	}
	code := func(s string) string { return call(1, "danger_delete", s) }
	passes := func(what, body, by string) {
		t.Helper()
		r.post("/a/mcp", tok, body)
		done++
		r.ranBy(done)
		if e := r.lastCall(); e.Decision != by || r.ran("a") != done {
			t.Errorf("%s: %+v", what, e)
		}
	}
	// asks makes a call that must come to the user, and answers it.
	asks := func(what, body, answer string) *Ask {
		t.Helper()
		r.ranBy(done)
		res := r.later("a", tok, body)
		a := r.asked()
		time.Sleep(20 * time.Millisecond)
		if r.ran("a") != done {
			t.Errorf("%s: it ran before the answer", what)
		}
		if err := r.h.Answer(a.ID, answer); err != nil {
			t.Errorf("%s: %v", what, err)
			r.h.Answer(a.ID, Deny)
			answer = Deny
		}
		<-res
		if answer != Deny {
			done++
		}
		return a
	}

	passes("only the scene", code("import bpy\nbpy.ops.mesh.primitive_cube_add()"), "rule")
	passes("a mere claim", send(`{"text":"x = 1","why":"import os"}`), "rule")
	a := asks("a module nobody knows", code("import foo"), Once)
	if len(a.Why) != 1 || len(a.Always) != 1 || !strings.Contains(a.Always[0]["zh"], "foo") {
		t.Errorf("%+v", a)
	}
	asks("once is once", code("import foo"), Always)
	passes("remembered", code("import foo\nfoo.x()"), Always)
	// One kind lets no other kind through, and several need every one.
	if a := asks("another module", code("import bar"), Deny); len(a.Why) != 1 {
		t.Errorf("%+v", a)
	}
	if a := asks("a known and a new kind", code("import foo\nbpy.ops.wm.open_mainfile(filepath=x)"), Deny); len(a.Why) != 1 || !strings.Contains(a.Always[0]["zh"], "open_mainfile") {
		t.Errorf("%+v", a)
	}
	for _, bad := range []string{"import subprocess", "import foo, subprocess", "import os\nos.remove('/x/y')", "exec(x)", "import os\nprint(os.environ)", "bpy.ops.wm.save_mainfile()"} {
		res := r.later("a", tok, code(bad))
		a := r.asked()
		if len(a.Always) != 0 || r.h.Answer(a.ID, Always) == nil {
			t.Errorf("%q can be allowed for good: %+v", bad, a)
		}
		r.h.Answer(a.ID, Deny)
		<-res
	}
	if got := r.h.Store().Plugin("a").Always["danger_delete"]; !slices.Equal(got, []string{"mod:foo"}) {
		t.Errorf("%v", got)
	}
	// Many kinds at once are more than anyone reads.
	var many strings.Builder
	for i := range maxKinds + 1 {
		fmt.Fprintf(&many, "import m%d\n", i)
	}
	if a := asks("many kinds", code(many.String()), Deny); len(a.Always) != 0 || len(a.Why) != maxKinds {
		t.Errorf("%+v", a)
	}
	// Arguments.
	asks("an argument nobody knows", send(`{"text":"x = 1","path":"y"}`), Always)
	passes("remembered", send(`{"text":"x = 1","path":"z"}`), Always)
	asks("another", send(`{"text":"x = 1","path":"z","mode":1}`), Deny)
	asks("code that is no text", send(`{"text":["import os"]}`), Deny)
	asks("the code twice", send(`{"text":"x = 1","TEXT":"import subprocess"}`), Deny)
	asks("a plugin's free tool with more", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"file":"x"}}}`, Deny)

	v := r.view("a")
	i := slices.IndexFunc(v.Tools, func(t ToolView) bool { return t.Name == "danger_delete" })
	if k := v.Tools[i].Known; len(k) != 2 || k[0].Kind != "mod:foo" || k[0].What["zh"] == "" {
		t.Errorf("%+v", k)
	}
	// It is on disk, and can be taken back.
	if st, _ := OpenStore(filepath.Join(r.dir, "data")); len(st.Plugin("a").Always["danger_delete"]) != 2 {
		t.Error("not saved")
	}
	r.h.Forget("a", "danger_delete", "mod:foo")
	asks("taken back", code("import foo"), Deny)
	passes("the other one stays", send(`{"text":"x = 1","path":"z"}`), Always)
	// Asking each time means all code, and forgets what was allowed.
	r.h.SetAccess("a", "danger_delete", plugin.Ask)
	if a := asks("each time", code("x = 1"), Once); len(a.Always) != 0 {
		t.Errorf("%+v", a)
	}
	r.h.SetAccess("a", "danger_delete", "")
	asks("forgotten", send(`{"text":"x = 1","path":"z"}`), Deny)
	// None of this can be reached through the MCP port.
	for _, p := range []string{"/api/plugins/a/forget", "/a/api/asks/x"} {
		if code, _ := r.post(p, tok, `{}`); code != 404 {
			t.Errorf("%s: %d", p, code)
		}
	}
	if _, b := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`); !strings.Contains(b, "is read before it runs") {
		t.Error(b)
	}
}

func TestFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test folder is in AppData, where nothing may be allowed for good")
	}
	t.Parallel()
	r := newRig(t)
	r.h.opt.AskTimeout = 150 * time.Millisecond
	tok := r.automatic("a")
	dir := filepath.Join(r.dir, "work")
	os.Mkdir(dir, 0o755)
	old, neu := filepath.Join(dir, "old.txt"), filepath.Join(dir, "new.txt")
	os.WriteFile(old, []byte("mine"), 0o644)
	run := func(code string) string {
		r.post("/a/mcp", tok, call(1, "danger_delete", code))
		return r.lastCall().Decision
	}
	write := func(p string) string { return run("open(r'" + p + "', 'w')") }
	want := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	want("a new file", write(neu), "timeout")
	r.h.remember("a", "danger_delete", []string{"write:" + dir})
	want("a new file, allowed", write(neu), Always)
	want("an old file", write(old), "timeout")
	want("a file somewhere else", write(filepath.Join(r.dir, "x", "out.txt")), "timeout")
	want("this program's own folder", write(filepath.Join(r.dir, "data", "config.json")), "timeout")

	// The fake server writes nothing, so do it here, the way a call would.
	during := func(p string, x review.Write) {
		w := r.h.made.before("a", []review.Write{x})
		os.WriteFile(p, []byte("1"), 0o644)
		r.h.made.after(w)
	}
	during(neu, review.Write{Path: neu})
	want("its own file", write(neu), Always)
	want("deleting its own file", run("import os\nos.remove('"+neu+"')"), Always)
	want("deleting an old one", run("import os\nos.remove('"+old+"')"), "timeout")
	os.WriteFile(neu, []byte("by hand"), 0o644)
	os.Chtimes(neu, time.Now(), time.Now().Add(time.Second))
	want("changed by someone else", write(neu), "timeout")

	frames := "for i in range(3):\n    open(f'" + dir + "/cam{i}.png', 'w')"
	want("names with numbers", run(frames), Always)
	during(filepath.Join(dir, "cam0.png"), review.Write{Path: dir + "/cam", End: ".png", More: true})
	want("the same again", run(frames), Always)
	os.WriteFile(filepath.Join(dir, "cam9.png"), nil, 0o644)
	want("over a picture of the user's", run(frames), "timeout")
	if _, b := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`); !strings.Contains(b, "New files may go to: "+dir) {
		t.Error(b)
	}
}
