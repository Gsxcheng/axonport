package hub

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"hub.local/internal/cage"
	"hub.local/internal/plugin"
)

// The test program plays the MCP servers itself, so the tests need nothing
// installed and run the same on every system.
func TestMain(m *testing.M) {
	cage.Step()                  // the jobs of another computer, on Linux
	if os.Getenv("PAIR") != "" { // as most people are: without the rights of an administrator
		if code, done := againOrdinary(); done {
			os.Exit(code)
		}
	}
	if len(os.Args) == 3 && os.Args[1] == TrialFlag {
		var t Trial
		json.Unmarshal([]byte(os.Args[2]), &t)
		if wrong, seen := t.Try(); len(wrong) > 0 {
			fmt.Println(strings.Join(wrong, "\n"))
			os.Exit(1)
		} else {
			json.NewEncoder(os.Stdout).Encode(seen)
			os.Exit(0)
		}
	}
	switch os.Getenv("FAKE") {
	case "stdio":
		fakeStdio()
	case "http":
		fakeHTTP()
	case "sleep":
		time.Sleep(time.Hour)
	default:
		os.Exit(m.Run())
	}
}

func fakeReply(method string, params json.RawMessage) any {
	switch method {
	case "initialize":
		return map[string]any{"protocolVersion": "2025-06-18", "serverInfo": map[string]string{"name": "fake", "version": "1"},
			"capabilities": map[string]any{"tools": map[string]bool{"listChanged": true}, "logging": map[string]any{}}, "instructions": "你好"}
	case "tools/list":
		var p struct{ Cursor string }
		json.Unmarshal(params, &p)
		if p.Cursor == "" {
			return map[string]any{"tools": []map[string]string{{"name": "echo"}, {"name": "danger_delete"}}, "nextCursor": "2"}
		}
		return map[string]any{"tools": []map[string]string{{"name": "crash"}, {"name": "slow"}}}
	}
	return map[string]any{}
}

func fakeStdio() {
	in := bufio.NewReader(os.Stdin)
	var mu sync.Mutex
	say := func(v any) { b, _ := json.Marshal(v); mu.Lock(); os.Stdout.Write(append(b, '\n')); mu.Unlock() }
	fmt.Println("a stray print")
	fmt.Fprintln(os.Stderr, "started, secret is", os.Getenv("SECRET"))
	if f := os.Getenv("CHILD_PID_FILE"); f != "" {
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "FAKE=sleep")
		c.Start()
		os.WriteFile(f, []byte(fmt.Sprint(c.Process.Pid)), 0o600)
	}
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return
		}
		var m struct {
			ID     json.RawMessage
			Method string
			Params json.RawMessage
		}
		json.Unmarshal(line, &m)
		if m.ID == nil {
			if m.Method == "notifications/cancelled" {
				fmt.Fprintln(os.Stderr, "cancelled")
			}
			continue
		}
		go func() {
			var p struct {
				Name      string
				Arguments map[string]string
				Meta      struct{ ProgressToken any } `json:"_meta"`
			}
			json.Unmarshal(m.Params, &p)
			var res any = fakeReply(m.Method, m.Params)
			if m.Method == "tools/call" {
				if p.Name != "echo" {
					fmt.Fprintln(os.Stderr, "server ran", p.Name)
				}
				switch p.Name {
				case "crash":
					os.Exit(3)
				case "slow":
					say(map[string]any{"jsonrpc": "2.0", "method": "notifications/progress", "params": map[string]any{"progressToken": p.Meta.ProgressToken, "progress": 1}})
					time.Sleep(1200 * time.Millisecond)
				}
				res = map[string]any{"content": []map[string]string{{"type": "text", "text": p.Arguments["text"]}}}
			}
			say(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": res})
		}()
	}
}

// fakeHTTP holds one session only, the way a server with a session limit does
// when it is full, and writes its port and a new token to a file.
func fakeHTTP() {
	l, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("PORT"))
	if err != nil {
		os.Exit(1)
	}
	tok := fmt.Sprintf("token-of-%d", os.Getpid())
	addr := l.Addr().String()
	b, _ := json.Marshal(map[string]any{"mcpEndpoint": "http://" + addr + "/mcp", "token": tok})
	os.WriteFile(os.Getenv("INFO"), b, 0o600)
	var mu sync.Mutex
	session, n, stale := "", 0, true
	http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+tok {
			w.WriteHeader(401)
			return
		}
		if r.Method == http.MethodDelete {
			session = ""
			return
		}
		var m struct {
			ID     json.RawMessage
			Method string
			Params json.RawMessage
		}
		json.NewDecoder(r.Body).Decode(&m)
		if m.Method == "initialize" {
			if session != "" {
				w.WriteHeader(503)
				return
			}
			n++
			session = fmt.Sprint("s", n)
			w.Header().Set("Mcp-Session-Id", session)
		} else if r.Header.Get("Mcp-Session-Id") != session {
			w.WriteHeader(404)
			return
		}
		if m.ID == nil {
			w.WriteHeader(202)
			return
		}
		res := fakeReply(m.Method, m.Params)
		if m.Method == "tools/call" {
			text := session
			if strings.Contains(string(m.Params), "bind") && stale {
				text, stale = "please Start a new MCP session", false
			}
			if strings.Contains(string(m.Params), "forget") {
				session = ""
			}
			res = map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": res})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\r\ndata: %s\r\n\r\n", b)
	}))
}

type rig struct {
	*testing.T
	h   *Hub
	srv *httptest.Server
	dir string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir()) // on a Mac it lies behind a link
	h, err := New(Options{Version: "test", DataDir: filepath.Join(dir, "data"), PluginsDir: filepath.Join(dir, "plugins"), AskTimeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{T: t, h: h, srv: httptest.NewServer(h.MCP()), dir: dir}
	t.Cleanup(func() { r.srv.Close(); h.Close() })
	return r
}

func (r *rig) add(id string, change func(*plugin.Manifest)) {
	r.Helper()
	exe, _ := os.Executable()
	m := plugin.Manifest{Schema: 1, ID: id, Name: id, Version: "1.0.0", Transport: "stdio",
		Run:    &plugin.Command{Command: exe, Env: map[string]string{"FAKE": "stdio"}},
		Access: []plugin.Rule{{Tools: []string{"*"}, Level: plugin.Allow}}}
	if change != nil {
		change(&m)
	}
	dir := filepath.Join(r.h.PluginsDir(), id)
	os.MkdirAll(dir, 0o755)
	b, _ := json.Marshal(m)
	os.WriteFile(filepath.Join(dir, plugin.ManifestName), b, 0o644)
	r.h.Rescan()
}

func (r *rig) start(id string) {
	r.Helper()
	err := r.h.Start(id, "")
	if n, ok := err.(*NeedsApproval); ok {
		err = r.h.Start(id, n.Digest)
	}
	if err != nil {
		r.Fatal(err)
	}
}

func (r *rig) view(id string) View {
	for _, v := range r.h.View().Plugins {
		if v.ID == id {
			return v
		}
	}
	r.Fatalf("no plugin %s", id)
	return View{}
}

func (r *rig) wait(id string, want State) View {
	r.Helper()
	for end := time.Now().Add(25 * time.Second); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
		if v := r.view(id); v.State == want {
			return v
		}
	}
	v := r.view(id)
	logs, _ := r.h.Logs(id)
	r.Fatalf("%s is %s (%s %s), want %s\n%s", id, v.State, v.Detail, v.Arg, want, strings.Join(logs, "\n"))
	return v
}

func (r *rig) post(path, token, body string, headers ...string) (int, string) {
	r.Helper()
	req, _ := http.NewRequest("POST", r.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (r *rig) token(id string) string {
	t, err := r.h.Store().Token(id)
	if err != nil {
		r.Fatal(err)
	}
	return t
}

func call(id any, tool, text string) string {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": map[string]string{"text": text}}})
	return string(b)
}

func TestNeedsApprovalFirstAndAfterAChange(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.add("a", nil)
	n, ok := r.h.Start("a", "").(*NeedsApproval)
	if !ok || n.Changed || len(n.Command) == 0 {
		t.Fatalf("got %+v", n)
	}
	if r.view("a").State != Stopped {
		t.Fatal("it ran before it was approved")
	}
	r.start("a")
	r.wait("a", Running)
	r.h.Stop("a")
	if err := r.h.Start("a", ""); err != nil {
		t.Fatalf("asked twice: %v", err)
	}
	r.h.Stop("a")
	os.WriteFile(filepath.Join(r.h.PluginsDir(), "a", "extra.py"), []byte("x"), 0o644)
	if n, ok := r.h.Start("a", "").(*NeedsApproval); !ok || !n.Changed {
		t.Fatal("a changed plugin started without asking")
	}
}

func TestCalls(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.add("a", func(m *plugin.Manifest) { m.Tools.Deny = []string{"*_delete"} })
	r.start("a")
	if v := r.wait("a", Running); len(v.Tools) != 3 {
		t.Fatalf("tools: %+v", v.Tools)
	}
	tok := r.token("a")

	code, body := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":"x-1","method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	if code != 200 || !strings.Contains(body, `"2025-03-26"`) || strings.Contains(body, "listChanged") || strings.Contains(body, "logging") || !strings.Contains(body, "你好") || !strings.Contains(body, `"id":"x-1"`) {
		t.Fatalf("initialize: %d %s", code, body)
	}
	if code, _ = r.post("/a/mcp", tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Fatalf("notification: %d", code)
	}
	if _, body = r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); strings.Contains(body, "danger") || !strings.Contains(body, `"nextCursor":"2"`) {
		t.Fatalf("list: %s", body)
	}
	if _, body = r.post("/a/mcp", tok, call(2, "danger_delete", "")); !strings.Contains(body, "switched off") {
		t.Fatalf("a denied tool was called: %s", body)
	}
	// Many callers with the same id at once must each get their own answer.
	var wg sync.WaitGroup
	for i := range 60 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			want := fmt.Sprintf("«%d»%s", i, strings.Repeat("字", 5000))
			if code, body := r.post("/a/mcp", tok, call(7, "echo", want)); code != 200 || !strings.Contains(body, want) {
				t.Errorf("call %d: %d %.80s", i, code, body)
			}
		}()
	}
	wg.Wait()
	// Progress comes back with the caller's own token.
	_, body = r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"slow","arguments":{"text":"done"},"_meta":{"progressToken":"mine"}}}`)
	if !strings.Contains(body, `"progressToken":"mine"`) || !strings.Contains(body, "done") || !strings.HasPrefix(body, "event: message") {
		t.Fatalf("progress: %s", body)
	}
	// A client that hangs up cancels the call.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", r.srv.URL+"/a/mcp", strings.NewReader(call(4, "slow", "")))
	req.Header.Set("Authorization", "Bearer "+tok)
	http.DefaultClient.Do(req)
	time.Sleep(500 * time.Millisecond)
	logs, _ := r.h.Logs("a")
	if all := strings.Join(logs, "\n"); !strings.Contains(all, "cancelled") || !strings.Contains(all, "a stray print") || !strings.Contains(all, "tools/call echo") {
		t.Fatalf("log:\n%s", all)
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.add("a", nil)
	r.add("b", nil)
	tok := r.token("a")
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	for _, c := range []struct {
		what, path, token string
		want              int
	}{
		{"right token", "/a/mcp", tok, 200}, {"no token", "/a/mcp", "", 401}, {"wrong token", "/a/mcp", tok + "x", 401},
		{"another plugin's token", "/b/mcp", tok, 401}, {"no such plugin", "/c/mcp", tok, 401},
		{"no short address set", "/mcp", tok, 401}, {"the management page", "/api/state", tok, 404}, {"root", "/", tok, 404},
		{"path tricks", "/a/../api/state", tok, 404}, {"deeper path", "/a/mcp/x", tok, 404},
	} {
		if got, body := r.post(c.path, c.token, ping); got != c.want {
			t.Errorf("%s: %d %s, want %d", c.what, got, body, c.want)
		}
	}
	r.h.Store().SetGlobal("", "a")
	if got, _ := r.post("/mcp", tok, ping); got != 200 {
		t.Errorf("short address: %d", got)
	}
	if got, body := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); got != 503 || !strings.Contains(body, "not running") {
		t.Errorf("stopped plugin: %d %s", got, body)
	}
	if got, body := r.post("/a/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "MCP-Protocol-Version", "2026-07-28"); got != 400 || strings.Contains(body, "-32022") {
		t.Errorf("newer protocol: %d %s", got, body)
	}
	if got, _ := r.post("/a/mcp", tok, `[]`); got != 400 {
		t.Errorf("batch: %d", got)
	}
	next, _ := r.h.Store().ResetToken("a")
	if got, _ := r.post("/a/mcp", tok, ping); got != 401 {
		t.Errorf("old token after a reset: %d", got)
	}
	if got, _ := r.post("/a/mcp", next, ping); got != 200 {
		t.Errorf("new token: %d", got)
	}
	resp, _ := http.Get(r.srv.URL + "/a/mcp")
	if resp.StatusCode != 401 {
		t.Errorf("GET without a token: %d", resp.StatusCode)
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "data", "config.json")); bytes.Contains(b, []byte(next)) {
		t.Error("the token is in config.json")
	}
	if runtime.GOOS == "windows" {
		if b, _ := os.ReadFile(filepath.Join(r.dir, "data", "secrets.json")); bytes.Contains(b, []byte(next)) || !bytes.Contains(b, []byte("dpapi:")) {
			t.Error("the token is not encrypted")
		}
	}
	st, err := OpenStore(filepath.Join(r.dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := st.Token("a"); again != next || err != nil {
		t.Errorf("the token did not survive a restart: %v", err)
	}
}

func alive(pid string) bool {
	if runtime.GOOS == "windows" {
		out, _ := exec.Command("tasklist", "/FI", "PID eq "+pid, "/NH").Output()
		return strings.Contains(string(out), pid)
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", pid).Output()
	return err == nil && !strings.HasPrefix(string(out), "Z")
}

func TestOneCrashLeavesTheOtherAlone(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	pidFile := filepath.Join(r.dir, "pid")
	r.add("a", func(m *plugin.Manifest) { m.Run.Env["CHILD_PID_FILE"] = pidFile })
	r.add("b", nil)
	r.start("a")
	r.start("b")
	r.wait("a", Running)
	r.wait("b", Running)
	since := r.view("b").Since
	first, _ := os.ReadFile(pidFile)
	if !alive(string(first)) {
		t.Fatal("no child to test with")
	}
	if code, body := r.post("/a/mcp", r.token("a"), call(1, "crash", "")); code != 502 || !strings.Contains(body, "stopped") {
		t.Fatalf("crash: %d %s", code, body)
	}
	if code, _ := r.post("/b/mcp", r.token("b"), call(1, "echo", "hi")); code != 200 {
		t.Fatal("the other plugin stopped answering")
	}
	r.wait("a", Running) // it comes back
	if v := r.view("b"); v.State != Running || v.Since != since {
		t.Fatal("the other plugin restarted")
	}
	if alive(string(first)) {
		t.Error("the crashed plugin left a program behind")
	}
	second, _ := os.ReadFile(pidFile)
	r.h.Stop("a")
	time.Sleep(200 * time.Millisecond)
	if alive(string(second)) {
		t.Error("stop left a program behind")
	}
}

func TestSettingsAndSecrets(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.add("a", func(m *plugin.Manifest) {
		m.Settings = []plugin.Setting{{Key: "pw", Secret: true, Required: true}, {Key: "name", Default: "d"}}
		m.Run.Env["SECRET"] = "${set:pw}"
	})
	r.start("a")
	if v := r.wait("a", Failed); v.Detail != "setting" || v.Arg != "pw" {
		t.Fatalf("%+v", v)
	}
	r.h.Stop("a")
	if err := r.h.SetSettings("a", map[string]string{"pw": "hunter2-very-secret"}); err != nil {
		t.Fatal(err)
	}
	r.start("a")
	v := r.wait("a", Running)
	if v.Settings[0].Value != "" || !v.Settings[0].Set {
		t.Error("the secret is shown")
	}
	logs, _ := r.h.Logs("a")
	if all := strings.Join(logs, "\n"); strings.Contains(all, "hunter2") || !strings.Contains(all, "secret is ***") {
		t.Errorf("log:\n%s", all)
	}
	if err := r.h.SetSettings("a", map[string]string{"nope": "1"}); err == nil {
		t.Error("an unknown setting was accepted")
	}
}

func freePort() string {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	return p
}

func TestProgramThatRunsByItself(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	info, port := filepath.Join(r.dir, "host.json"), freePort()
	r.add("a", func(m *plugin.Manifest) {
		m.Transport, m.Run = "http", nil
		m.HTTP = &plugin.HTTP{URL: "${json:" + info + "#mcpEndpoint}", Headers: map[string]string{"Authorization": "Bearer ${json:" + info + "#token}"},
			RenewOn: []string{"Start a new MCP session"}}
	})
	r.start("a")
	if v := r.wait("a", Waiting); v.Detail != "file" {
		t.Fatalf("%+v", v)
	}
	launch := func() *exec.Cmd {
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "FAKE=http", "PORT="+port, "INFO="+info)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Process.Kill() })
		return c
	}
	c := launch()
	if v := r.wait("a", Running); !v.External || !v.ConnectOnly {
		t.Fatalf("%+v", v)
	}
	tok := r.token("a")
	for range 5 { // all through one session
		if code, body := r.post("/a/mcp", tok, call(1, "echo", "")); code != 200 || !strings.Contains(body, `"s1"`) {
			t.Fatalf("%d %s", code, body)
		}
	}
	if code, body := r.post("/a/mcp", tok, call(1, "echo", "bind")); code != 200 || !strings.Contains(body, `"s2"`) {
		t.Fatalf("it did not take a new session when asked to: %d %s", code, body)
	}
	time.Sleep(2100 * time.Millisecond)
	r.post("/a/mcp", tok, call(1, "echo", "forget"))
	if code, body := r.post("/a/mcp", tok, call(1, "echo", "")); code != 200 || !strings.Contains(body, `"s3"`) {
		t.Fatalf("a lost session was not replaced: %d %s", code, body)
	}
	// The program restarts with another token. The caller notices nothing.
	c.Process.Kill()
	c.Wait()
	launch()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if code, _ := r.post("/a/mcp", tok, call(1, "echo", "")); code == 200 {
			break
		} else if time.Now().After(end) {
			t.Fatal("it did not come back after the program restarted")
		}
	}
}

func TestProgramStartedByThePlugin(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	info, port := filepath.Join(r.dir, "host.json"), freePort()
	r.add("a", func(m *plugin.Manifest) {
		m.Transport = "http"
		m.Run.Env = map[string]string{"FAKE": "http", "PORT": port, "INFO": info}
		m.HTTP = &plugin.HTTP{URL: "http://127.0.0.1:" + port + "/mcp", Headers: map[string]string{"Authorization": "Bearer ${json:" + info + "#token}"}}
	})
	r.start("a")
	if v := r.wait("a", Running); v.External {
		t.Fatal("it is ours")
	}
	r.h.Stop("a")
	if Listening("127.0.0.1:" + port) {
		t.Fatal("still running after stop")
	}
}

func TestFolders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bad := filepath.Join(r.h.PluginsDir(), "bad")
	os.MkdirAll(bad, 0o755)
	os.WriteFile(filepath.Join(bad, plugin.ManifestName), []byte(`{"schema":1,"id":"bad","nmae":"x"}`), 0o644)
	r.add("a", nil)
	if v := r.h.View(); len(v.Broken) != 1 || !strings.Contains(v.Broken[0].Error, "nmae") || len(v.Plugins) != 1 {
		t.Fatalf("%+v", v)
	}
	if v, err := r.h.PrepareText("no-such-program --x", "New", ""); err != nil {
		t.Fatal(err)
	} else if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	if v := r.wait("new", Failed); v.Detail != "command" {
		t.Fatalf("%+v", v)
	}
	r.start("a")
	r.wait("a", Running)
	if err := r.h.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(r.h.PluginsDir(), ".removed", "a-*", plugin.ManifestName)); len(left) != 1 || r.h.Has("a") {
		t.Fatal("the folder should have moved to .removed")
	}
}

func TestSeed(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	old := filepath.Join(r.dir, "old.txt")
	os.WriteFile(old, []byte(strings.Repeat("k", 48)+"\n"), 0o600)
	file := filepath.Join(r.dir, "local.json")
	b, _ := json.Marshal(LocalFile{PublicBase: "https://x.example.com", RootPlugin: "a", Settings: map[string]map[string]string{"a": {"port": "1"}}, ImportTokens: map[string]string{"a": old}})
	os.WriteFile(file, b, 0o600)
	same := func(s string) string { return s }
	if err := r.h.Store().Seed(file, same); err != nil {
		t.Fatal(err)
	}
	if r.token("a") != strings.Repeat("k", 48) || r.h.Store().Plugin("a").Settings["port"] != "1" {
		t.Fatal("not taken over")
	}
	r.h.Store().SetGlobal("", "")
	r.h.Store().Seed(file, same)
	if base, _ := r.h.Store().Global(); base != "" {
		t.Fatal("taken over twice")
	}
}
