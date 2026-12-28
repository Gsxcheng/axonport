package clients

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const token = "tok-0123456789abcdef"

func TestJSON(t *testing.T) {
	entry := map[string]string{"url": "u"}
	for name, c := range map[string]struct{ in, out string }{
		"no file":      {"", "{\n  \"mcpServers\": {\n    \"axonport\": {\n      \"url\": \"u\"\n    }\n  }\n}\n"},
		"empty object": {"{}", "{\n  \"mcpServers\": {\n    \"axonport\": {\n      \"url\": \"u\"\n    }\n  }\n}"},
		"no servers yet": {"{\n  \"a\": 1.50,\n  \"b\": [1, 2]\n}\n",
			"{\n  \"a\": 1.50,\n  \"b\": [1, 2],\n  \"mcpServers\": {\n    \"axonport\": {\n      \"url\": \"u\"\n    }\n  }\n}\n"},
		"empty servers, tabs, Windows lines": {"{\r\n\t\"mcpServers\": {},\r\n\t\"z\": 0\r\n}",
			"{\r\n\t\"mcpServers\": {\r\n\t\t\"axonport\": {\r\n\t\t\t\"url\": \"u\"\r\n\t\t}\r\n\t},\r\n\t\"z\": 0\r\n}"},
		"comments and a comma at the end": {"\ufeff// mine\n{\n  \"mcpServers\": {\n    // \"axonport\": {},\n    \"x\": {\"url\": \"http://a//b\"}, /* } */\n  },\n}\n",
			"\ufeff// mine\n{\n  \"mcpServers\": {\n    // \"axonport\": {},\n    \"x\": {\"url\": \"http://a//b\"},\n    \"axonport\": {\n      \"url\": \"u\"\n    }, /* } */\n  },\n}\n"},
		"one line": {`{"mcpServers":{"x":{}},"q":"\"}{"}`, "{\"mcpServers\":{\"x\":{},\n    \"axonport\": {\n      \"url\": \"u\"\n    }},\"q\":\"\\\"}{\"}"},
	} {
		got, err := putJSON([]byte(c.in), group, "axonport", entry)
		if err != nil || string(got) != c.out {
			t.Errorf("%s: %v\n got %q\nwant %q", name, err, got, c.out)
			continue
		}
		if now, err := getJSON(got, group, "axonport"); err != nil || !strings.Contains(string(now), `"u"`) {
			t.Errorf("%s: reads %q %v", name, now, err)
		}
		again, err := putJSON(got, group, "axonport", map[string]string{"url": "v"})
		if err != nil || strings.Replace(string(again), `"v"`, `"u"`, 1) != c.out {
			t.Errorf("%s: a second time %v %q", name, err, again)
		}
		// Taking it out again leaves the text as it was, but for an empty group.
		back, err := cutJSON(got, group, "axonport")
		if err != nil || strings.Contains(string(back), `"url": "u"`) {
			t.Errorf("%s: cut %v %q", name, err, back)
		}
		if strings.Contains(c.in, `"x"`) && string(back) != c.in {
			t.Errorf("%s: cut\n got %q\nwant %q", name, back, c.in)
		}
	}
	for _, bad := range []string{"[]", "{", `{"a" 1}`, `{"mcpServers": []}`, `{"mcpServers": "x"}`, "{} {}", `{"a": tru}`, "null", `{"a": 1 "b": 2}`} {
		if got, err := putJSON([]byte(bad), group, "axonport", entry); err == nil {
			t.Errorf("%q was changed to %q", bad, got)
		}
	}
	// Between others, and first of them.
	in := "{\n  \"mcpServers\": {\n    \"axonport\": {\"a\": 1},\n    \"x\": 1\n  }\n}\n"
	if got, err := cutJSON([]byte(in), group, "axonport"); err != nil || string(got) != "{\n  \"mcpServers\": {\n    \"x\": 1\n  }\n}\n" {
		t.Errorf("%v %q", err, got)
	}
}

func TestTOML(t *testing.T) {
	text := "[mcp_servers.axonport]\nurl = \"u\"\nhttp_headers = { A = \"b\" }"
	for name, in := range map[string]string{
		"no file": "",
		"others":  "model = \"x\"\n\n[mcp_servers.other]\ncommand = \"y\"\nargs = [\n  [\"a\"],\n  \"[mcp_servers.axonport]\",\n]\n\n[mcp_servers.other.env]\nK = '''\n[mcp_servers.axonport]\n'''\n\n# about the tail\n[tail]\nq = 1 # ]\n",
		"windows": "a = 1\r\n[t.\"b c\"]\r\nk = \"\\\"\"\r\n",
	} {
		got, err := putTOML([]byte(in), "mcp_servers", "axonport", text)
		if err != nil || !strings.HasPrefix(string(got), strings.TrimSpace(in)) {
			t.Errorf("%s: %v %q", name, err, got)
			continue
		}
		if now, err := getTOML(got, "mcp_servers", "axonport"); err != nil || strings.TrimSpace(strings.ReplaceAll(now, "\r", "")) != text {
			t.Errorf("%s: reads %q %v", name, now, err)
		}
		if again, err := putTOML(got, "mcp_servers", "axonport", text); err != nil || string(again) != string(got) {
			t.Errorf("%s: a second time %v %q", name, err, again)
		}
		if back, err := cutTOML(got, "mcp_servers", "axonport"); err != nil || strings.TrimSpace(string(back)) != strings.TrimSpace(in) {
			t.Errorf("%s: cut %v %q", name, err, back)
		}
	}
	in := "[mcp_servers.axonport]\nurl = \"old\"\n[mcp_servers.axonport.http_headers]\nA = \"x\"\n\n# next\n[z]\n"
	if got, err := cutTOML([]byte(in), "mcp_servers", "axonport"); err != nil || string(got) != "\n# next\n[z]\n" {
		t.Errorf("%v %q", err, got)
	}
	for _, bad := range []string{"mcp_servers = {}", "[mcp_servers]\naxonport = { url = \"x\" }", "mcp_servers.axonport.url = 1", "a = \"", "[a", "a = [", "= 1"} {
		if got, err := putTOML([]byte(bad), "mcp_servers", "axonport", text); err == nil {
			t.Errorf("%q was changed to %q", bad, got)
		}
	}
}

func place(t *testing.T, system string) Place {
	return Place{system, t.TempDir(), func(string) string { return "" }}
}

func TestPrograms(t *testing.T) {
	for _, system := range []string{"windows", "darwin", "linux"} {
		for _, p := range Programs {
			at := place(t, system)
			if p.Bundle && system != "linux" && system != "darwin" || !p.Bundle {
				if p.Found(at) {
					t.Errorf("%s is found on an empty %s", p.ID, system)
				}
			}
			if p.Bundle {
				if system == "windows" {
					os.MkdirAll(at.local("Packages", "Claude_abc"), 0o755)
					if !p.Found(at) {
						t.Error("Claude is not found")
					}
				}
				continue
			}
			file, backup := p.File(at), filepath.Join(at.Home, "b", "x")
			os.MkdirAll(filepath.Dir(file), 0o755)
			was := "{\n  \"mine\": 1\n}\n"
			if p.toml {
				was = "mine = 1\n"
			}
			os.WriteFile(file, []byte(was), 0o640)
			if !p.Found(at) {
				t.Errorf("%s is not found on %s", p.ID, system)
			}
			if err := p.Connect(at, "http://127.0.0.1:9192/mcp", token, backup); err != nil {
				t.Fatal(p.ID, err)
			}
			now, err := p.Now(at)
			if err != nil || !strings.Contains(now, token) || strings.Contains(Mask(now), token) || strings.Contains(Mask(p.Entry("u", token)), token) {
				t.Errorf("%s: %q %v", p.ID, now, err)
			}
			if b, _ := os.ReadFile(backup); string(b) != was {
				t.Errorf("%s: backup %q", p.ID, b)
			}
			if err := p.Disconnect(at, "another", backup); err != nil {
				t.Error(err)
			}
			if again, _ := p.Now(at); again != now {
				t.Errorf("%s: an entry with another token went", p.ID)
			}
			if err := p.Disconnect(at, token, ""); err != nil {
				t.Error(err)
			}
			if now, _ = p.Now(at); now != "" {
				t.Errorf("%s: still there: %q", p.ID, now)
			}
			if b, _ := os.ReadFile(file); !strings.Contains(string(b), "mine") {
				t.Errorf("%s: %q", p.ID, b)
			}
			// A file that cannot be read is left alone.
			os.WriteFile(file, []byte("{ oops = "), 0o640)
			if p.Connect(at, "u", token, "") == nil {
				t.Errorf("%s: a broken file was changed", p.ID)
			}
			if b, _ := os.ReadFile(file); string(b) != "{ oops = " {
				t.Errorf("%s: %q", p.ID, b)
			}
			if l, _ := os.ReadDir(filepath.Dir(file)); len(l) > 3 {
				t.Errorf("%s: files are left over: %v", p.ID, l)
			}
		}
	}
}

func TestLinkedFile(t *testing.T) {
	at := place(t, "linux")
	real := filepath.Join(at.Home, "dotfiles.json")
	os.WriteFile(real, []byte("{}"), 0o600)
	p := Find("claude-code")
	if err := os.Symlink(real, p.File(at)); err != nil {
		t.Skip(err)
	}
	if err := p.Connect(at, "u", token, ""); err != nil {
		t.Fatal(err)
	}
	if i, _ := os.Lstat(p.File(at)); i.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), token) {
		t.Errorf("%q", b)
	}
}

func TestBundle(t *testing.T) {
	b, err := Bundle("http://127.0.0.1:9192/mcp", token)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) != 3 {
		t.Fatal(err)
	}
	f, _ := z.Open("manifest.json")
	var m struct {
		Server struct {
			MCP struct{ Env map[string]string } `json:"mcp_config"`
		}
	}
	if err := json.NewDecoder(f).Decode(&m); err != nil || m.Server.MCP.Env["AXONPORT_TOKEN"] != token {
		t.Errorf("%v %+v", err, m)
	}
}
