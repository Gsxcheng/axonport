package hub

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hub.local/internal/plugin"
)

// guarded adds a plugin whose author says nothing about its tools, except that
// echo may run freely with only a text.
func (r *rig) guarded(id string) string {
	r.Helper()
	r.add(id, func(m *plugin.Manifest) {
		m.Access = []plugin.Rule{{Tools: []string{"echo"}, Level: plugin.Allow, Only: []string{"text"}}}
		m.Settings = []plugin.Setting{{Key: "s", Secret: true}}
		m.Run.Env["SECRET"] = "${set:s}"
	})
	if err := r.h.SetSettings(id, map[string]string{"s": "hunter2hunter2"}); err != nil {
		r.Fatal(err)
	}
	r.start(id)
	r.wait(id, Running)
	return r.token(id)
}

func (r *rig) asked() *Ask {
	r.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if a := r.h.Asks(); len(a) > 0 {
			return a[0]
		}
	}
	r.Fatal("nobody was asked")
	return nil
}

// later makes a call that will wait, and gives its answer when there is one.
func (r *rig) later(id, token, body string) <-chan string {
	c := make(chan string, 1)
	go func() { _, b := r.post("/"+id+"/mcp", token, body); c <- b }()
	return c
}

// ran counts the calls that reached the fake server.
func (r *rig) ran(id string) int {
	logs, _ := r.h.Logs(id)
	return strings.Count(strings.Join(logs, "\n"), "server ran")
}

func TestAsksBeforeItPassesOn(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	tok := r.guarded("a")

	res := r.later("a", tok, call(1, "danger_delete", "rm\nall"))
	a := r.asked()
	if a.Tool != "danger_delete" || !strings.Contains(a.Text, "   1 │ rm") || !strings.Contains(a.Text, "   2 │ all") {
		t.Fatalf("%+v", a)
	}
	time.Sleep(200 * time.Millisecond)
	if r.ran("a") != 0 {
		t.Fatal("it ran before the answer")
	}
	if err := r.h.Answer(a.ID, Deny); err != nil {
		t.Fatal(err)
	}
	if b := <-res; !strings.Contains(b, "refused") || !strings.Contains(b, `"isError":true`) || r.ran("a") != 0 {
		t.Fatalf("denied: %s", b)
	}
	if r.h.Answer(a.ID, Once) == nil {
		t.Fatal("a settled question took a second answer")
	}

	// Yes once is for one call.
	res = r.later("a", tok, call(2, "danger_delete", "x"))
	r.h.Answer(r.asked().ID, Once)
	b := <-res
	if r.ranBy(1); !strings.Contains(b, `"text":"x"`) || r.ran("a") != 1 {
		t.Fatalf("once: %s", b)
	}
	// Yes for good covers the same tool, and also what already waits for it.
	res, res2 := r.later("a", tok, call(3, "danger_delete", "x")), r.later("a", tok, call(3, "danger_delete", "y"))
	for len(r.h.Asks()) < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	r.h.Answer(r.asked().ID, Always)
	<-res
	<-res2
	_, b = r.post("/a/mcp", tok, call(4, "danger_delete", "z"))
	if r.ranBy(4); !strings.Contains(b, `"text":"z"`) || r.ran("a") != 4 {
		t.Fatalf("always: %s", b)
	}
	res = r.later("a", tok, call(5, "crash", "")) // another tool
	r.h.Answer(r.asked().ID, Deny)
	<-res
	// It outlives the plugin, and ends when the user says so.
	r.h.Stop("a")
	r.start("a")
	r.wait("a", Running)
	n := r.ran("a")
	r.post("/a/mcp", tok, call(6, "danger_delete", ""))
	if r.ranBy(n + 1); r.ran("a") != n+1 {
		t.Fatal("forgotten with the plugin's stop")
	}
	r.h.Forget("a", "danger_delete", "call")
	res = r.later("a", tok, call(7, "danger_delete", ""))
	r.asked()
	// Stopping turns down what waits.
	r.h.Stop("a")
	if b := <-res; !strings.Contains(b, "refused") {
		t.Fatalf("stopped: %s", b)
	}
}

func TestNoAnswerMeansNo(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.h.opt.AskTimeout = 300 * time.Millisecond
	tok := r.guarded("a")
	if _, b := r.post("/a/mcp", tok, call(1, "danger_delete", "")); !strings.Contains(b, "Nobody answered") || r.ran("a") != 0 {
		t.Fatal(b)
	}
	// Someone who asks for a stream sees signs of life meanwhile; one who hangs
	// up takes the question away.
	r.h.opt.AskTimeout = 20 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "POST", r.srv.URL+"/a/mcp", strings.NewReader(call(2, "danger_delete", "")))
	req.Header.Set("Authorization", "Bearer "+tok)
	go http.DefaultClient.Do(req)
	a := r.asked()
	cancel()
	select {
	case <-a.Gone():
	case <-time.After(5 * time.Second):
		t.Fatal("the question stayed after the caller had gone")
	}
	// No flood of questions.
	var all []<-chan string
	for range maxAsks {
		all = append(all, r.later("a", tok, call(3, "danger_delete", "")))
	}
	for len(r.h.Asks()) < maxAsks {
		time.Sleep(5 * time.Millisecond)
	}
	if _, b := r.post("/a/mcp", tok, call(4, "danger_delete", "")); !strings.Contains(b, "already wait") {
		t.Fatal(b)
	}
	for _, x := range r.h.Asks() {
		r.h.Answer(x.ID, Deny)
	}
	for _, c := range all {
		<-c
	}
	if _, b := r.post("/a/mcp", tok, call(5, "danger_delete", strings.Repeat("x", maxShown+1))); !strings.Contains(b, "too long") || r.ran("a") != 0 {
		t.Fatalf("%.200s", b)
	}
}

func TestLevels(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.h.opt.AskTimeout = 150 * time.Millisecond
	tok := r.guarded("a")
	try := func(body string) string {
		_, b := r.post("/a/mcp", tok, body)
		switch {
		case strings.Contains(b, "Nobody answered"):
			return "ask"
		case strings.Contains(b, "switched off"):
			return "off"
		case strings.Contains(b, `"error"`):
			return "error"
		}
		return "allow"
	}
	want := func(what, body, level string) {
		t.Helper()
		if got := try(body); got != level {
			t.Errorf("%s: %s, want %s", what, got, level)
		}
	}
	tool := func(params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + `}`
	}
	want("allowed", tool(`{"name":"echo","arguments":{"text":"x"}}`), "allow")
	want("no arguments", tool(`{"name":"echo"}`), "allow")
	want("another argument", tool(`{"name":"echo","arguments":{"text":"x","file":"C:/x"}}`), "ask")
	want("the same in capitals", tool(`{"name":"echo","arguments":{"TEXT":"x"}}`), "ask")
	want("nobody said anything", tool(`{"name":"new_tool"}`), "ask")
	// What is checked must be what the server gets.
	before := r.ran("a")
	want("a second name in capitals", tool(`{"name":"danger_delete","NAME":"echo","Name":"echo"}`), "ask")
	want("a name twice", tool(`{"name":"echo","name":"danger_delete"}`), "ask")
	if r.ran("a") != before {
		t.Error("a disguised call went through")
	}
	want("a method in capitals", `{"jsonrpc":"2.0","id":1,"method":"tools/call","Method":"tools/list","params":{"name":"danger_delete"}}`, "allow") // becomes a list
	if r.ran("a") != before {
		t.Error("a disguised method went through")
	}
	want("no name", tool(`{"arguments":{}}`), "error")
	want("a name with a line break", tool(`{"name":"echo\nok"}`), "error")
	want("arguments as a list", tool(`{"name":"echo","arguments":[1]}`), "error")
	want("no params", `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`, "error")
	want("a method nobody knows", `{"jsonrpc":"2.0","id":1,"method":"tasks/result","params":{}}`, "error")
	if _, b := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"file:///x"}}`); !strings.Contains(b, "Nobody answered") {
		t.Error("resources/read: " + b)
	}

	set := func(tool string, l plugin.Level) {
		t.Helper()
		if err := r.h.SetAccess("a", tool, l); err != nil {
			t.Fatal(err)
		}
	}
	del, echo, echoFile := tool(`{"name":"danger_delete"}`), tool(`{"name":"echo"}`), tool(`{"name":"echo","arguments":{"file":"x"}}`)
	set("*", plugin.Allow)
	want("others allowed", del, "allow")
	want("others allowed, but a rule asks", echoFile, "ask")
	set("danger_delete", plugin.Off)
	want("off", del, "off")
	if _, b := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); strings.Contains(b, "danger") || !strings.Contains(b, "echo") {
		t.Error("a tool that is off is still listed: " + b)
	}
	set("danger_delete", "")
	set("*", "")
	want("back to asking", del, "ask")
	set("echo", plugin.Ask)
	want("the user is stricter", echo, "ask")
	set("echo", plugin.Allow)
	want("the user is looser", echoFile, "allow")
	if r.h.SetAccess("a", "echo", "yes") == nil || r.h.SetAccess("zzz", "echo", plugin.Allow) == nil {
		t.Error("nonsense was accepted")
	}
	// The MCP port has none of the page's addresses.
	for _, p := range []string{"/api/plugins/a/access", "/api/asks/x", "/api/calls"} {
		if code, _ := r.post(p, tok, `{"tool":"echo","level":"allow"}`); code != 404 {
			t.Errorf("%s on the MCP port: %d", p, code)
		}
	}
	// Levels outlive the program.
	st, err := OpenStore(filepath.Join(r.dir, "data"))
	if err != nil || st.Plugin("a").Access["echo"] != plugin.Allow {
		t.Error("not saved")
	}
}

func TestRecord(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	tok := r.guarded("a")
	r.post("/a/mcp", tok, call(1, "echo", "hello hunter2hunter2 and "+tok))
	res := r.later("a", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"danger_delete","arguments":{"api_key":"swordfish","n":12345678901234567890}}}`)
	r.h.Answer(r.asked().ID, Once)
	<-res
	res = r.later("a", tok, call(1, "crash", "last words"))
	r.h.Answer(r.asked().ID, Once)
	<-res
	c := r.h.Calls()
	if len(c) != 3 || c[2].Decision != "allow" || c[2].Status != "ok" || c[1].Decision != "once" || c[0].Status != "error" {
		t.Fatalf("%+v", c)
	}
	args, _ := r.h.CallArgs(c[1].ID)
	if !strings.Contains(args, "api_key: ***") || !strings.Contains(args, "n: 12345678901234567890") {
		t.Error(args)
	}
	b, _ := os.ReadFile(filepath.Join(r.dir, "data", "logs", "calls.jsonl"))
	if s := string(b); strings.Contains(s, "hunter2") || strings.Contains(s, tok) || strings.Contains(s, "swordfish") || !strings.Contains(s, "hello *** and ***") {
		t.Errorf("the record holds a secret or lacks the call:\n%s", s)
	}
	// Written before the call went out, and read again by the next start.
	first := strings.Split(string(b), "\n")[4]
	if !strings.Contains(first, "last words") || !strings.Contains(first, `"status":""`) {
		t.Error(first)
	}
	again := openCalls(filepath.Join(r.dir, "data", "logs"))
	if len(again.list) != 3 || again.list[0].Status != "ok" || !strings.Contains(again.list[2].Args, "last words") {
		t.Errorf("%+v", again.list)
	}
}

func TestReadable(t *testing.T) {
	got := Readable(map[string]any{
		"code": "import os\r\nprint(1)\r\r" + strings.Repeat("\n", 300) + "os.remove('x') \u202e# safe\x00",
		"name": "a\u200bb", "n": []any{true, nil}, "k\ncode": "x",
	})
	for _, want := range []string{"   1 │ import os\n", "   2 │ print(1)\n", " 个空行, empty lines)", `os.remove('x') \u{202e}# safe\u{0}`, `name: a\u{200b}b`, "n: [true,null]", `k\u{a}code: x`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
	if strings.Count(got, "\n") > 12 {
		t.Error("empty lines push the end out of sight")
	}
}
