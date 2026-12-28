package hub

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"hub.local/internal/clients"
)

// The real programs, connected the way the page does it. They have to be
// installed (see .github/workflows/test.yml) and need no account: they are only
// asked to reach their servers.
func TestRealAIs(t *testing.T) {
	if os.Getenv("AIS") == "" {
		t.Skip("AIS is not set")
	}
	r := newRig(t)
	home := filepath.Join(r.dir, "home")
	r.h.places.at = &clients.Place{System: runtime.GOOS, Home: home, Env: func(string) string { return "" }}
	r.h.SetMCP(strings.TrimPrefix(r.srv.URL, "http://"), "")
	for _, d := range []string{".claude", ".codex", ".gemini", ".copilot"} {
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	r.add("a", nil)
	r.start("a")
	r.wait("a", Running)
	env := append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "GEMINI_CLI_TRUST_WORKSPACE=true", "DISABLE_AUTOUPDATER=1", "NO_PROXY=127.0.0.1,localhost")
	command := func(t *testing.T, name string, args ...string) *exec.Cmd {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		t.Cleanup(cancel)
		c := exec.CommandContext(ctx, name, args...)
		c.Env, c.Dir, c.WaitDelay = env, home, time.Second
		return c
	}
	// speak sends lines to a program and returns the answer to the last one.
	speak := func(t *testing.T, c *exec.Cmd, next func(answer map[string]json.RawMessage) string, lines ...string) string {
		in, _ := c.StdinPipe()
		out, _ := c.StdoutPipe()
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { in.Close(); c.Process.Kill(); c.Wait() }()
		for _, l := range lines {
			io.WriteString(in, l+"\n")
		}
		s := bufio.NewScanner(out)
		s.Buffer(nil, 16<<20)
		for s.Scan() {
			var m map[string]json.RawMessage
			json.Unmarshal(s.Bytes(), &m)
			switch string(m["id"]) {
			case "2":
				io.WriteString(in, next(m)+"\n")
			case "3":
				return s.Text()
			}
		}
		t.Fatal("no answer", s.Err())
		return ""
	}
	came := func(t *testing.T, id, said string) {
		t.Helper()
		if v := r.ai(id); !v.On || v.Used == 0 {
			t.Errorf("it did not come: %+v\n%s", v, said)
		}
	}

	t.Run("claude-code", func(t *testing.T) {
		r.connect("claude-code")
		out, err := command(t, "claude", "mcp", "list").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Connected") {
			t.Errorf("%v\n%s", err, out)
		}
		came(t, "claude-code", string(out))
	})
	t.Run("gemini", func(t *testing.T) {
		r.connect("gemini")
		out, err := command(t, "gemini", "mcp", "list").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Connected") {
			t.Errorf("%v\n%s", err, out)
		}
		came(t, "gemini", string(out))
	})
	t.Run("copilot", func(t *testing.T) {
		r.connect("copilot")
		out, err := command(t, "copilot", "mcp", "get", "axonport").CombinedOutput()
		if err != nil || !strings.Contains(string(out), r.srv.URL) {
			t.Errorf("%v\n%s", err, out)
		}
	})
	t.Run("codex", func(t *testing.T) {
		// On Windows it asks the system where the person's folder is, so the
		// pretended one does not reach it. GitHub throws the machine away.
		if runtime.GOOS == "windows" {
			if os.Getenv("CI") == "" {
				t.Skip("it would change your own settings")
			}
			mine, err := os.UserHomeDir()
			if err != nil {
				t.Fatal(err)
			}
			os.MkdirAll(filepath.Join(mine, ".codex"), 0o755)
			was := r.h.places.at
			r.h.places.at = &clients.Place{System: runtime.GOOS, Home: mine, Env: func(string) string { return "" }}
			defer func() { r.h.places.at = was }()
		}
		r.connect("codex")
		got := speak(t, command(t, "codex", "app-server"), func(m map[string]json.RawMessage) string {
			var x struct{ Thread struct{ ID string } }
			json.Unmarshal(m["result"], &x)
			return `{"id":3,"method":"mcpServer/tool/call","params":{"threadId":"` + x.Thread.ID + `","server":"axonport","tool":"a__echo","arguments":{"text":"hello"}}}`
		}, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"test","title":"test","version":"1"},"capabilities":{"experimentalApi":true}}}`, `{"method":"initialized"}`, `{"id":2,"method":"thread/start","params":{}}`)
		if !strings.Contains(got, "hello") {
			t.Error(got)
		}
		came(t, "codex", got)
	})
	// Not the Claude app itself, but what it runs.
	t.Run("claude-desktop", func(t *testing.T) {
		file, err := r.h.ConnectAI("claude-desktop")
		if err != nil {
			t.Fatal(err)
		}
		z, err := zip.OpenReader(file)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		dir := t.TempDir()
		if err := os.CopyFS(dir, z); err != nil {
			t.Fatal(err)
		}
		var m struct {
			Server struct {
				MCP struct {
					Command string
					Args    []string
					Env     map[string]string
				} `json:"mcp_config"`
			}
		}
		b, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
		json.Unmarshal(b, &m)
		c := command(t, m.Server.MCP.Command, strings.ReplaceAll(m.Server.MCP.Args[0], "${__dirname}", dir))
		for k, v := range m.Server.MCP.Env {
			c.Env = append(c.Env, k+"="+v)
		}
		got := speak(t, c, func(m map[string]json.RawMessage) string {
			if !strings.Contains(string(m["result"]), "a__echo") {
				t.Errorf("%s", m["result"])
			}
			return call(3, "a__echo", "hello")
		}, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
		if !strings.Contains(got, "hello") {
			t.Error(got)
		}
		came(t, "claude-desktop", got)
	})
}
