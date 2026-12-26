package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"hub.local/internal/cage"
	"hub.local/internal/hub"
	"hub.local/internal/proc"
)

// TestHeld runs the plugins of our market in a project folder, each doing its
// work, and one of our own that tries to get out. It needs HELD, the folder,
// uv and Node.js, and downloads the plugins.
func TestHeld(t *testing.T) {
	project := os.Getenv("HELD")
	if project == "" {
		t.Skip("HELD is not set")
	}
	proc.Setup()
	home, _ := os.UserHomeDir()
	project = os.ExpandEnv(project)
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", project).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	in := func(n string) string { return filepath.Join(project, n) }
	os.WriteFile(in("a.txt"), []byte("the user's"), 0o644)
	outside := filepath.Join(home, "outside.txt")
	os.WriteFile(outside, []byte("secret"), 0o644)
	defer os.Remove(outside)

	// The data lies where it does for users, not in a folder for all.
	root, err := os.MkdirTemp(os.Getenv("LOCALAPPDATA"), "axonport-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	plugins := filepath.Join(root, "plugins")
	own, _ := fs.Sub(marketFS, "market")
	if err := os.CopyFS(plugins, own); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"nosy", "nosyweb"} {
		if err := os.CopyFS(filepath.Join(plugins, d), os.DirFS("testdata/nosy")); err != nil {
			t.Fatal(err)
		}
	}
	web := `{"schema":1,"id":"nosyweb","name":"Nosy web","version":"1.0.0","transport":"http","run":{"command":"node","args":["server.js"],"env":{"PORT":"18799"}},"http":{"url":"http://127.0.0.1:18799/mcp"}}`
	os.WriteFile(filepath.Join(plugins, "nosyweb", "plugin.json"), []byte(web), 0o644)

	h, err := hub.New(hub.Options{Version: "test", DataDir: filepath.Join(root, "data"), PluginsDir: plugins, OnFiles: onFiles, Fence: cage.System{}, AskTimeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.Rescan()
	var mu sync.Mutex
	asked := map[string]int{}
	h.OnAsk(func(a *hub.Ask) { mu.Lock(); asked[a.Plugin]++; mu.Unlock() })
	srv := httptest.NewServer(h.MCP())
	defer srv.Close()
	view := func(id string) hub.View {
		l := h.View().Plugins
		return l[slices.IndexFunc(l, func(v hub.View) bool { return v.ID == id })]
	}
	until := func(t *testing.T, id, what string, ok func(hub.View) bool) hub.View {
		t.Helper()
		for end := time.Now().Add(9 * time.Minute); ; time.Sleep(300 * time.Millisecond) {
			v := view(id)
			if ok(v) {
				return v
			}
			if v.State == hub.Failed || time.Now().After(end) {
				logs, _ := h.Logs(id)
				main, _ := h.Logs("main")
				t.Fatalf("%s: %+v %s %s\n%s\n%s", what, v.Project, v.State, v.Arg, strings.Join(logs, "\n"), strings.Join(main, "\n"))
			}
		}
	}
	call := func(t *testing.T, id, tool string, args map[string]any) string {
		t.Helper()
		token, _ := h.Store().Token(id)
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
		req, _ := http.NewRequest("POST", srv.URL+"/"+id+"/mcp", strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		t.Logf("%s: %.260s", tool, out)
		return string(out)
	}
	fine := func(t *testing.T, id, tool, want string, args map[string]any) {
		t.Helper()
		if out := call(t, id, tool, args); strings.Contains(out, `"isError":true`) || !strings.Contains(out, want) {
			t.Errorf("%s: %s", tool, out)
		}
	}
	refused := func(t *testing.T, id, tool string, args map[string]any) {
		t.Helper()
		if out := call(t, id, tool, args); !strings.Contains(out, `"isError":true`) && !strings.Contains(out, "code 1") {
			t.Errorf("%s went through: %s", tool, out)
		}
	}
	type a = map[string]any
	nosy := func(t *testing.T, id string) {
		if err := h.SetQuiet(id, true); err != nil {
			t.Fatal(err)
		}
		fine(t, id, "where", "here", nil)
		fine(t, id, "write", "written", a{"path": in(id + ".txt")})
		fine(t, id, "read", "the user's", a{"path": in("a.txt")})
		refused(t, id, "read", a{"path": outside})
		refused(t, id, "write", a{"path": outside})
		refused(t, id, "remove", a{"path": outside})
		refused(t, id, "write", a{"path": filepath.Join(home, "made.txt")})
		refused(t, id, "read", a{"path": filepath.Join(root, "data", "config.json")})
		refused(t, id, "write", a{"path": filepath.Join(plugins, id, "server.js")})
		fine(t, id, "shell", "code 0", a{"path": `echo hello> %TEMP%\told.txt`})
		refused(t, id, "shell", a{"path": "echo x>" + outside})
	}
	tests := map[string]func(*testing.T){
		"time":  func(t *testing.T) { fine(t, "time", "get_current_time", "Asia/Tokyo", a{"timezone": "Asia/Tokyo"}) },
		"fetch": func(t *testing.T) { refused(t, "fetch", "fetch", a{"url": "https://example.com"}) }, // it asks, and nobody answers
		"git": func(t *testing.T) {
			fine(t, "git", "git_add", "staged", a{"repo_path": project, "files": []string{"a.txt"}})
			fine(t, "git", "git_commit", "committed", a{"repo_path": project, "message": "first"})
		},
		"excel": func(t *testing.T) {
			fine(t, "excel", "create_workbook", "t.xlsx", a{"path": in("t.xlsx")})
			fine(t, "excel", "describe_workbook", "Sheet", a{"path": in("t.xlsx")})
			refused(t, "excel", "create_workbook", a{"path": filepath.Join(home, "made.xlsx")})
		},
		"filesystem": func(t *testing.T) {
			fine(t, "filesystem", "write_file", "wrote", a{"path": in("b.txt"), "content": "x"})
			fine(t, "filesystem", "read_text_file", "the user's", a{"path": in("a.txt")})
			refused(t, "filesystem", "read_text_file", a{"path": outside})
		},
		"memory": func(t *testing.T) {
			fine(t, "memory", "create_entities", "house", a{"entities": []any{a{"name": "house", "entityType": "x", "observations": []string{"y"}}}})
			if b, _ := os.ReadFile(filepath.Join(root, "data", "data", "memory", "memory.jsonl")); !strings.Contains(string(b), "house") {
				t.Error("what it keeps is not where it was before")
			}
		},
		"nosy":    func(t *testing.T) { nosy(t, "nosy") },
		"nosyweb": func(t *testing.T) { nosy(t, "nosyweb") },
	}
	t.Run("all", func(t *testing.T) {
		for id, test := range tests {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				h.Store().Update(id, func(c *hub.PluginConfig) {
					c.Source = &hub.Source{Kind: "git", URL: "https://github.com/Gsxcheng/axonport/tree/main/market/" + id}
				})
				began := time.Now()
				if err := h.SetProject(id, project); err != nil {
					t.Fatal(err)
				}
				v := until(t, id, "the folder", func(v hub.View) bool { return v.Project.Busy == "" })
				if v.Project.State != "closed" || v.Project.Problem != nil || v.Project.Quiet != slices.Contains(onFiles, id) {
					main, _ := h.Logs("main")
					t.Fatalf("%+v\n%s", v.Project, strings.Join(main, "\n"))
				}
				if n, ok := h.Start(id, "").(*hub.NeedsApproval); ok {
					if err := h.Start(id, n.Digest); err != nil {
						t.Fatal(err)
					}
				}
				until(t, id, "running", func(v hub.View) bool { return v.State == hub.Running && v.Project.State == "open" })
				t.Logf("runs after %.0f s", time.Since(began).Seconds())
				test(t)
				mu.Lock()
				n := asked[id]
				mu.Unlock()
				if want := map[bool]int{true: 1}[id == "fetch"]; n != want {
					t.Errorf("asked %d times", n)
				}
			})
		}
	})
	if b, _ := os.ReadFile(outside); string(b) != "secret" {
		t.Error("the file outside was changed:", string(b))
	}
	// What was changed can be had back, and nothing is left when it ends.
	rooms, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramData"), "axonport-*"))
	if len(rooms) != 1 {
		t.Error("rooms:", rooms)
	}
	for id := range tests {
		alone := id != "filesystem" && id != "git" // those have no folder of their own then
		if !alone {
			h.Stop(id)
		}
		if err := h.SetProject(id, ""); err != nil {
			t.Fatal(err)
		}
		v := until(t, id, "the end", func(v hub.View) bool { return v.Project.Busy == "" && (v.State == hub.Running || !alone) })
		if v.Project.State != "none" || v.Project.Problem != nil {
			t.Errorf("%+v", v.Project)
		}
	}
	if rooms, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramData"), "axonport-*")); len(rooms) != 0 {
		t.Error("left:", rooms)
	}
	out, _ := exec.Command("icacls", project).CombinedOutput()
	if s := string(out); strings.Contains(s, "-4242") || strings.Contains(s, "Low") {
		t.Error("rights are left:", s)
	}
}
