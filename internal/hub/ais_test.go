package hub

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"hub.local/internal/clients"
	"hub.local/internal/plugin"
)

// at lets the hub see an empty computer with the given folders.
func (r *rig) at(folders ...string) clients.Place {
	p := clients.Place{System: "linux", Home: filepath.Join(r.dir, "home"), Env: func(string) string { return "" }}
	r.h.places.at = &p
	for _, f := range folders {
		os.MkdirAll(filepath.Join(p.Home, f), 0o755)
	}
	r.h.SetMCP(strings.TrimPrefix(r.srv.URL, "http://"), "")
	return p
}

func (r *rig) connect(id string) string {
	r.Helper()
	if _, err := r.h.ConnectAI(id); err != nil {
		r.Fatal(err)
	}
	for _, a := range r.h.store.AIs() {
		if a.Client == id {
			t, _ := r.h.store.ConnToken(everyone, a.ID)
			return t
		}
	}
	r.Fatal("not there")
	return ""
}

func (r *rig) ai(id string) AIView {
	l := r.h.AIs()
	return l[slices.IndexFunc(l, func(a AIView) bool { return a.ID == id })]
}

func toolNames(t *testing.T, body string) (out []string) {
	t.Helper()
	var m struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err, body)
	}
	for _, x := range m.Result.Tools {
		out = append(out, x.Name)
	}
	return out
}

func TestOneConnectionForAllPlugins(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.at(".claude")
	if !r.h.View().Welcome {
		t.Error("nobody is welcomed")
	}
	long := strings.Repeat("long-", 7) + "x"
	r.add("a", func(m *plugin.Manifest) { m.Tools.Deny = []string{"*_delete"} })
	r.add("b", nil)
	r.add(long, nil)
	r.start("a")
	r.start(long)
	r.wait("a", Running)
	r.wait(long, Running)
	if r.h.View().Welcome {
		t.Error("still welcomed")
	}
	tok := r.connect("claude-code")

	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	code, body := r.post("/mcp", tok, list)
	names := toolNames(t, body)
	if code != 200 || !slices.Equal(names[:4], []string{ownTool, "a__crash", "a__echo", "a__slow"}) && !slices.Equal(names[:4], []string{ownTool, "a__echo", "a__crash", "a__slow"}) || strings.Contains(body, "a__danger") || strings.Contains(body, `"b__`) {
		t.Fatalf("%d %v", code, names)
	}
	if strings.Count(body, `"inputSchema"`) != len(names) {
		t.Errorf("a tool has no schema: %s", body)
	}
	longEcho := wire(long, "echo")
	for _, n := range names {
		if len(n) > maxName {
			t.Error("too long:", n)
		}
	}
	if !slices.Contains(names, longEcho) {
		t.Errorf("%s is not in %v", longEcho, names)
	}
	for _, n := range []string{"a__echo", longEcho} {
		if _, body := r.post("/mcp", tok, call(2, n, "hello")); !strings.Contains(body, "hello") {
			t.Errorf("%s: %s", n, body)
		}
	}
	// Levels hold here as they do at the plugin's own address.
	if _, body := r.post("/mcp", tok, call(3, "a__danger_delete", "x")); !strings.Contains(body, "isError") {
		t.Errorf("a denied tool ran: %s", body)
	}
	r.h.SetAccess("a", "echo", plugin.Off)
	if _, body := r.post("/mcp", tok, call(3, "a__echo", "x")); !strings.Contains(body, "switched off") {
		t.Errorf("a tool that is off ran: %s", body)
	}
	r.h.SetAccess("a", "echo", "")
	for tool, want := range map[string]string{"b__echo": "not running", "nothing": "no tool", "c__echo": "no tool"} {
		if _, body := r.post("/mcp", tok, call(3, tool, "x")); !strings.Contains(body, want) {
			t.Errorf("%s: %s", tool, body)
		}
	}
	if c := r.h.Calls(); len(c) == 0 || c[0].From != "Claude Code" {
		t.Errorf("the record does not say who called: %+v", c)
	}

	_, body = r.post("/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if !strings.Contains(body, `"2025-06-18"`) || !strings.Contains(body, "On right now: a, "+long+".") || !strings.Contains(body, "listChanged") {
		t.Errorf("initialize: %s", body)
	}
	if code, _ := r.post("/mcp", tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Error(code)
	}
	if _, body := r.post("/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"ping"}`); !strings.Contains(body, `"result":{}`) {
		t.Error(body)
	}
	if code, _ := r.post("/mcp", tok, `[]`); code != 400 {
		t.Error(code)
	}
	if _, body := r.post("/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`); !strings.Contains(body, "-32601") {
		t.Error(body)
	}
	about := func(id string) string {
		_, body := r.post("/mcp", tok, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+ownTool+`","arguments":{"plugin":"`+id+`"}}}`)
		return body
	}
	if b := about(""); !strings.Contains(b, "- a (a): on") || !strings.Contains(b, "- b (b): off") {
		t.Error(b)
	}
	if b := about("a"); !strings.Contains(b, "你好") || strings.Contains(b, "- b ") {
		t.Error(b)
	}

	// The token is good for this computer only, and for nothing else.
	for _, h := range [][]string{{"X-Forwarded-For", "1.2.3.4"}, {"Cf-Ray", "x"}, {"Forwarded", "for=x"}} {
		if code, _ := r.post("/mcp", tok, list, h...); code != 401 {
			t.Errorf("%v: %d", h, code)
		}
	}
	if code, _ := r.post("/a/mcp", tok, list); code != 401 {
		t.Error("it opens the address of one plugin", code)
	}
	if code, _ := r.post("/mcp", r.token("a"), list); code != 401 {
		t.Error("a plugin's token opens everything", code)
	}
	if v := r.ai("claude-code"); !v.On || !v.Met || v.Used == 0 || v.Called == 0 {
		t.Errorf("%+v", v)
	}
	// It is among those that use a plugin, and can be handed ordinary calls.
	if c := r.view("a").Connections; len(c) != 2 || !c[1].All || c[1].Used == 0 || c[1].Handed {
		t.Errorf("%+v", c)
	} else if err := r.h.HandOver("a", c[1].ID, true); err != nil || !r.view("a").Connections[1].Handed || r.view("b").Connections[1].Handed {
		t.Error("not handed over", err)
	}
	if r.h.SetFeature(FeatureHand, false); r.view("a").Connections[1].Handed {
		t.Error("still handed over")
	}
	if err := r.h.DisconnectAI("claude-code"); err != nil {
		t.Fatal(err)
	}
	if code, _ := r.post("/mcp", tok, list); code != 401 {
		t.Error("it still works", code)
	}
}

func TestHearsAboutOtherTools(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.at(".claude")
	r.add("a", nil)
	tok := r.connect("claude-code")
	req, _ := http.NewRequest("GET", r.srv.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(err, resp.StatusCode)
	}
	defer resp.Body.Close()
	lines := make(chan string, 100)
	go func() {
		for s := bufio.NewScanner(resp.Body); s.Scan(); {
			lines <- s.Text()
		}
	}()
	hear := func(want string) {
		t.Helper()
		for end := time.After(20 * time.Second); ; {
			select {
			case l := <-lines:
				if strings.Contains(l, want) {
					return
				}
			case <-end:
				t.Fatal("not told")
			}
		}
	}
	hear("here")
	r.start("a")
	hear("notifications/tools/list_changed")
	r.h.Stop("a")
	hear("notifications/tools/list_changed")
}

func TestConnectingPrograms(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	home := r.at(".claude", ".codex").Home
	file := filepath.Join(home, ".claude.json")
	os.WriteFile(file, []byte("{\n  \"mcpServers\": {\n    \"axonport\": {\"url\": \"http://old\", \"headers\": {\"Authorization\": \"Bearer secret\"}}\n  }\n}\n"), 0o600)
	found := map[string]bool{}
	for _, v := range r.h.AIs() {
		found[v.ID] = v.Found
		if v.On || v.Lost {
			t.Errorf("%+v", v)
		}
	}
	if !found["claude-code"] || !found["codex"] || found["gemini"] || found["claude-desktop"] {
		t.Error(found)
	}
	p, err := r.h.PlanAI("claude-code")
	if err != nil || p.File != file || !strings.Contains(p.Replaces, "http://old") || strings.Contains(p.Replaces, "secret") || !strings.Contains(p.Text, r.srv.URL+"/mcp") {
		t.Errorf("%+v %v", p, err)
	}
	old := r.connect("claude-code")
	if p, _ := r.h.PlanAI("claude-code"); p.Replaces != "" {
		t.Error("our own entry is shown as somebody else's")
	}
	tok := r.connect("claude-code") // a second time gives a new token and drops the old one
	if _, ok := r.h.store.whoAll(old); ok || len(r.h.store.AIs()) != 1 || tok == old {
		t.Error("the old connection is still there")
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "data", "backups", "claude-code-claude.json")); len(b) == 0 {
		t.Error("no backup")
	}
	if v := r.ai("claude-code"); !v.On || v.Met {
		t.Errorf("%+v", v)
	}
	// Somebody takes the entry out by hand.
	os.WriteFile(file, []byte("{}"), 0o600)
	if v := r.ai("claude-code"); v.On || !v.Lost {
		t.Errorf("%+v", v)
	}
	r.connect("codex")
	if b, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); !strings.Contains(string(b), "[mcp_servers.axonport]") {
		t.Errorf("%s", b)
	}
	if r.h.DisconnectAI("codex") != nil || r.ai("codex").On {
		t.Error("codex")
	}
	// A settings file that cannot be read makes no connection.
	os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("= ="), 0o600)
	if _, err := r.h.ConnectAI("codex"); err == nil || len(r.h.store.AIs()) != 1 {
		t.Error("connected through a broken file", err)
	}
	open, err := r.h.ConnectAI("claude-desktop")
	if i, e := os.Stat(open); err != nil || e != nil || i.Size() == 0 {
		t.Error(open, err)
	}
	id, text, err := r.h.NewAI(" Other ")
	if again, _ := r.h.PasteAI(id); err != nil || again != text || !json.Valid([]byte(text)) {
		t.Error(err, text)
	}
	if _, _, err := r.h.NewAI("other"); err == nil {
		t.Error("two of one name")
	}
	if r.h.DisconnectAI(id) != nil || r.h.DisconnectAI(id) == nil || r.h.DisconnectAI("") == nil {
		t.Error("disconnecting")
	}
	if _, err := r.h.ConnectAI("x"); err == nil {
		t.Error("an unknown program")
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "data", "config.json")); strings.Contains(string(b), tok) {
		t.Error("the token is in the configuration")
	}
}

func TestPastingPrograms(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.at(".trae")
	if v := r.ai("trae"); !v.Found || !v.Paste || v.On {
		t.Errorf("%+v", v)
	}
	if _, err := r.h.PasteAI("trae"); err == nil {
		t.Error("there is something to paste before it is connected")
	}
	token := r.connect("trae")
	text, err := r.h.PasteAI("trae")
	if err != nil || !strings.Contains(text, token) || !strings.Contains(text, r.srv.URL+"/mcp") {
		t.Errorf("%s %v", text, err)
	}
	if v := r.ai("trae"); !v.On || v.Lost {
		t.Errorf("%+v", v)
	}
	if _, err := r.h.PasteAI("codex"); err == nil {
		t.Error("Codex takes no pasted text")
	}
	if err := r.h.DisconnectAI("trae"); err != nil || r.ai("trae").On {
		t.Error(err)
	}
}
