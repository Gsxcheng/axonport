package hub

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hub.local/internal/cage"
	"hub.local/internal/pair"
)

// Two computers in one test: a helper that runs jobs held in its folder, and
// a main computer whose AI uses it through a plugin.
func TestPairing(t *testing.T) {
	if cage.Usable() != nil {
		t.Skip("jobs cannot be held on this system: ", cage.Usable())
	}
	if runtime.GOOS == "windows" && os.Getenv("PAIR") == "" {
		t.Skip("PAIR is not set: on Windows it runs as an ordinary user, see the job pair in test.yml")
	}
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	port := freePort()
	os.Setenv("AXONPORT_NAME", "helper-pc")
	helper, err := New(Options{Version: "test", DataDir: filepath.Join(dir, "h"), PluginsDir: filepath.Join(dir, "hp"), Jobs: cage.System{}, AskTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(helper.Close)
	os.Setenv("AXONPORT_NAME", "main-pc")
	main, err := New(Options{Version: "test", DataDir: filepath.Join(dir, "m"), PluginsDir: filepath.Join(dir, "mp"), AskTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	os.Unsetenv("AXONPORT_NAME")
	t.Cleanup(main.Close)
	work, here := filepath.Join(dir, "work"), filepath.Join(dir, "here")
	os.MkdirAll(work, 0o755)
	os.MkdirAll(here, 0o755)
	if err := helper.pair.book.SetHelper(func(s *pair.Settings) { s.Port = atoi(port) }); err != nil {
		t.Fatal(err)
	}
	if err := helper.SetHelper(true, work); err != nil {
		t.Fatal(err)
	}
	w, err := helper.HelperCode(true)
	if err != nil {
		t.Fatal(err)
	}
	helper.OnPairing(func(a pair.Asking) {
		shot(t, "pairing.json", a)
		go helper.AnswerPairing(a.ID, a.Name == "main-pc")
	})
	id, err := main.PairWith(context.Background(), "127.0.0.1:"+port, w.Code, here)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{T: t, h: main, srv: httptest.NewServer(main.MCP()), dir: dir}
	defer r.srv.Close()
	r.wait(id, Running)
	tok := r.token(id)
	run := func(n int, args map[string]any) string {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": n, "method": "tools/call", "params": map[string]any{"name": args["tool"], "arguments": args["args"]}})
		_, out := r.post("/"+id+"/mcp", tok, string(b))
		return out
	}
	os.WriteFile(filepath.Join(here, "in.txt"), []byte("from main"), 0o644)
	if out := run(1, map[string]any{"tool": pair.ToolSend, "args": map[string]any{"paths": []string{"in.txt"}}}); !strings.Contains(out, `\"files\": 1`) {
		t.Fatal(out)
	}
	cmd := "cat in.txt > out.txt; echo held > " + filepath.Join(dir, "escape.txt")
	if runtime.GOOS == "windows" {
		cmd = "type in.txt > out.txt & echo held > " + filepath.Join(dir, "escape.txt")
	}
	out := run(2, map[string]any{"tool": pair.ToolRun, "args": map[string]any{"command": cmd}})
	if !strings.Contains(out, "state") {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Fatal("a job wrote outside its folder: " + out)
	}
	if b, _ := os.ReadFile(filepath.Join(work, "out.txt")); string(b) != "from main" && !strings.HasPrefix(string(b), "from main") {
		t.Fatalf("out.txt holds %q: %s", b, out)
	}
	if out := run(3, map[string]any{"tool": pair.ToolFetch, "args": map[string]any{"paths": []string{"out.txt"}}}); !strings.Contains(out, `\"files\": 1`) {
		t.Fatal(out)
	}
	// An AI that is connected once, for all plugins, has the helper as well.
	r.at(".claude")
	ai := r.connect("claude-code")
	if _, out := r.post("/mcp", ai, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+wire(id, pair.ToolRun)+`","arguments":{"command":"echo together"}}}`); !strings.Contains(out, `\"output\": \"together`) {
		t.Fatal(out)
	}
	jobs := len(helper.pair.helper.Jobs.List())
	// A download is asked about on the main computer; nobody answers here.
	main.OnAsk(func(a *Ask) { shot(t, "ask.json", a) })
	out = run(4, map[string]any{"tool": pair.ToolRun, "args": map[string]any{"command": "pip install requests"}})
	if !strings.Contains(out, "Nobody answered") {
		t.Fatal(out)
	}
	if n := len(helper.pair.helper.Jobs.List()); n != jobs {
		t.Fatalf("%d jobs ran on the helper, %d before", n, jobs)
	}
	// Cut off from the main computer: both forget.
	if err := main.Unpair(context.Background(), strings.TrimPrefix(id, pairPrefix)); err != nil {
		t.Fatal(err)
	}
	if len(helper.pair.book.Mains()) != 0 || len(main.pair.book.Helpers()) != 0 {
		t.Fatal("still paired")
	}
	if _, out := r.post("/mcp", ai, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); strings.Contains(out, id) {
		t.Fatal("the AI still sees its tools: " + out)
	}
}

// shot writes what a window would show into SHOTS, for the pictures that the
// job pair in test.yml takes of the real windows.
func shot(t *testing.T, name string, v any) {
	dir := os.Getenv("SHOTS")
	if dir == "" {
		return
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		t.Error(err)
	}
}

func atoi(s string) (n int) {
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
