// Package clients connects the AI programs on this computer: it knows where
// each keeps its MCP servers, puts one entry there and takes it out again.
package clients

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/plugin"
)

// Place is the computer, as far as the programs' folders go.
type Place struct {
	System string // as in runtime.GOOS
	Home   string
	Env    func(string) string
}

func Here() Place {
	h, _ := os.UserHomeDir()
	return Place{runtime.GOOS, h, os.Getenv}
}

// Program is an AI program that can be connected.
type Program struct {
	ID   string
	Name string
	// Bundle says that the program takes no entry in a file. It opens a file
	// of ours and asks its user.
	Bundle bool
	// Paste says that its user has to paste the entry in, because its maker
	// does not say where it is kept.
	Paste bool

	file  func(Place) string   // that holds its servers
	signs func(Place) []string // any of these means that the program is here
	entry func(url, token string) any
	toml  bool
	in    string // the object of the file that holds the entries, if not group
}

const group = "mcpServers"

func (p *Program) group() string {
	if p.in != "" {
		return p.in
	}
	return group
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// A question to the user may take two minutes and a render longer, so the
// programs that would give up early are told to wait for ten.
type httpEntry struct {
	Tools       []string          `json:"tools,omitempty"`
	Type        string            `json:"type,omitempty"`
	URL         string            `json:"url"`
	Headers     map[string]string `json:"headers"`
	Timeout     int               `json:"timeout,omitempty"`
	ToolTimeout int               `json:"toolTimeoutMs,omitempty"`
}

func streamable(kind string) func(url, token string) any {
	return func(url, token string) any { return httpEntry{Type: kind, URL: url, Headers: bearer(token)} }
}

func isThere(path string) bool { _, err := os.Stat(path); return err == nil }

// under gives a path below a folder that an environment variable may move.
func under(env string, def ...string) func(Place, ...string) string {
	return func(p Place, more ...string) string {
		base := ""
		if env != "" {
			base = p.Env(env)
		}
		if base == "" {
			base = filepath.Join(append([]string{p.Home}, def...)...)
		}
		return filepath.Join(append([]string{base}, more...)...)
	}
}

var (
	claudeDir  = under("CLAUDE_CONFIG_DIR", ".claude")
	codexDir   = under("CODEX_HOME", ".codex")
	cursorDir  = under("", ".cursor")
	copilotDir = under("COPILOT_HOME", ".copilot")
	geminiDir  = under("", ".gemini")
	workDir    = under("WORKBUDDY_CONFIG_DIR", ".workbuddy")
	buddyDir   = under("CODEBUDDY_CONFIG_DIR", ".codebuddy")
	qoderDir   = under("", ".qoder")
	kimiDir    = under("KIMI_CODE_HOME", ".kimi-code")
	qwenDir    = under("", ".qwen")
	xdgDir     = under("XDG_CONFIG_HOME", ".config") // on Windows too
)

// roaming and local are where programs keep their data.
func (p Place) roaming(more ...string) string {
	base := ""
	switch p.System {
	case "windows":
		if base = p.Env("APPDATA"); base == "" {
			base = filepath.Join(p.Home, "AppData", "Roaming")
		}
	case "darwin":
		base = filepath.Join(p.Home, "Library", "Application Support")
	default:
		base = filepath.Join(p.Home, ".config")
	}
	return filepath.Join(append([]string{base}, more...)...)
}

func (p Place) local(more ...string) string {
	base := p.Env("LOCALAPPDATA")
	if base == "" {
		base = filepath.Join(p.Home, "AppData", "Local")
	}
	return filepath.Join(append([]string{base}, more...)...)
}

// Programs lists all of them in the order of the page. How each takes a server
// is written down by its maker:
//
//	https://code.claude.com/docs/en/mcp (the desktop app's Code tab reads the same file)
//	https://learn.chatgpt.com/docs/extend/mcp (the desktop app, the command line and the editors share it)
//	https://docs.grok.com/build/agents-window/mcp (Cursor until November 2026)
//	https://code.visualstudio.com/docs/agents/reference/mcp-configuration
//	https://antigravity.google/docs/ide-mcp (the app, the editor and the command line share it)
//	https://geminicli.com/docs/tools/mcp-server
//	https://claude.com/docs/connectors/building/mcpb
//	https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/MCP-Guide
//	https://www.tencentcloud.com/document/product/1256/77286 (CodeBuddy's editor)
//	https://www.workbuddy.ai/docs/cli/mcp (and its command line)
//	https://docs.qoder.com/cli/mcp-reference
//	https://docs.qoder.com/user-guide/chat/model-context-protocol
//	https://www.kimi.com/code/docs/en/kimi-code-cli/customization/mcp.html
//	https://qwenlm.github.io/qwen-code-docs/zh/users/features/mcp/
//	https://opencode.ai/docs/mcp-servers.md
var Programs = []Program{
	{ID: "claude-code", Name: "Claude Code",
		file: func(p Place) string {
			if p.Env("CLAUDE_CONFIG_DIR") != "" {
				return claudeDir(p, ".claude.json")
			}
			return filepath.Join(p.Home, ".claude.json")
		},
		signs: func(p Place) []string { return []string{claudeDir(p), filepath.Join(p.Home, ".claude.json")} },
		entry: func(url, token string) any { return httpEntry{Type: "http", URL: url, Headers: bearer(token)} }},
	{ID: "codex", Name: "ChatGPT / Codex", toml: true,
		file:  func(p Place) string { return codexDir(p, "config.toml") },
		signs: func(p Place) []string { return []string{codexDir(p)} }},
	// Its folder lies inside the one of Gemini CLI: neither means the other.
	{ID: "antigravity", Name: "Antigravity",
		file: func(p Place) string { return geminiDir(p, "config", "mcp_config.json") },
		signs: func(p Place) []string {
			return []string{geminiDir(p, "antigravity*"), geminiDir(p, "config", "mcp_config.json"), filepath.Join(p.Home, ".antigravity*")}
		},
		entry: func(url, token string) any {
			return struct {
				URL     string            `json:"serverUrl"`
				Headers map[string]string `json:"headers"`
				Timeout int               `json:"timeoutSeconds"` // else a call ends after three minutes
			}{url, bearer(token), 600}
		}},
	// It runs on the engine of CodeBuddy's command line.
	{ID: "workbuddy", Name: "WorkBuddy",
		file:  func(p Place) string { return workDir(p, "mcp.json") },
		signs: func(p Place) []string { return []string{workDir(p)} },
		entry: streamable("streamableHttp")},
	{ID: "cursor", Name: "Grok Build",
		file:  func(p Place) string { return cursorDir(p, "mcp.json") },
		signs: func(p Place) []string { return []string{cursorDir(p)} },
		entry: func(url, token string) any { return httpEntry{URL: url, Headers: bearer(token)} }},
	{ID: "copilot", Name: "GitHub Copilot",
		file:  func(p Place) string { return copilotDir(p, "mcp-config.json") },
		signs: func(p Place) []string { return []string{copilotDir(p), p.roaming("Code", "User")} },
		entry: func(url, token string) any {
			return httpEntry{Tools: []string{"*"}, Type: "http", URL: url, Headers: bearer(token)}
		}},
	{ID: "gemini", Name: "Gemini CLI",
		file: func(p Place) string { return geminiDir(p, "settings.json") },
		signs: func(p Place) []string {
			return []string{geminiDir(p, "settings.json"), geminiDir(p, "installation_id")}
		},
		entry: httpURL},
	{ID: "claude-desktop", Name: "Claude Desktop", Bundle: true,
		signs: func(p Place) []string {
			switch p.System {
			case "windows":
				return []string{p.local("Packages", "Claude_*"), p.local("Packages", "AnthropicPBC.Claude_*"), p.local("AnthropicClaude"), p.roaming("Claude")}
			case "darwin":
				return []string{"/Applications/Claude.app", filepath.Join(p.Home, "Applications", "Claude.app"), p.roaming("Claude")}
			}
			return nil // it runs on these two only
		}},
	{ID: "codebuddy", Name: "CodeBuddy",
		file: func(p Place) string {
			// The editor reads mcp.json, and so does the command line unless
			// there is a .mcp.json.
			if f := buddyDir(p, ".mcp.json"); isThere(f) && !isThere(buddyDir(p, "mcp.json")) {
				return f
			}
			return buddyDir(p, "mcp.json")
		},
		signs: func(p Place) []string { return []string{buddyDir(p)} },
		entry: streamable("streamableHttp")},
	{ID: "trae", Name: "Trae", Paste: true,
		signs: func(p Place) []string {
			return []string{p.roaming("Trae*"), p.roaming("TRAE*"), filepath.Join(p.Home, ".trae*")}
		},
		entry: streamable("")},
	{ID: "qoder", Name: "Qoder", Paste: true, // its editor and QoderWork
		signs: func(p Place) []string { return []string{p.roaming("Qoder*")} },
		entry: streamable("streamable-http")},
	{ID: "qoder-cli", Name: "Qoder CLI",
		file:  func(p Place) string { return qoderDir(p, "settings.json") },
		signs: func(p Place) []string { return []string{qoderDir(p, "settings.json"), qoderDir(p, ".auth")} },
		entry: func(url, token string) any {
			return httpEntry{Type: "http", URL: url, Headers: bearer(token), Timeout: 600_000}
		}},
	{ID: "kimi", Name: "Kimi Code",
		file:  func(p Place) string { return kimiDir(p, "mcp.json") },
		signs: func(p Place) []string { return []string{kimiDir(p)} },
		entry: func(url, token string) any {
			return httpEntry{URL: url, Headers: bearer(token), ToolTimeout: 600_000}
		}},
	{ID: "qwen", Name: "Qwen Code",
		file:  func(p Place) string { return qwenDir(p, "settings.json") },
		signs: func(p Place) []string { return []string{qwenDir(p)} },
		entry: httpURL},
	{ID: "opencode", Name: "OpenCode", in: "mcp/servers",
		file: func(p Place) string {
			if f := xdgDir(p, "opencode", "opencode.jsonc"); isThere(f) {
				return f
			}
			return xdgDir(p, "opencode", "opencode.json")
		},
		signs: func(p Place) []string { return []string{xdgDir(p, "opencode")} },
		entry: func(url, token string) any {
			return struct {
				Type    string            `json:"type"`
				URL     string            `json:"url"`
				OAuth   bool              `json:"oauth"` // it would look for a sign-in page
				Headers map[string]string `json:"headers"`
				Timeout map[string]int    `json:"timeout"`
			}{"remote", url, false, bearer(token), map[string]int{"execution": 600_000}}
		}},
	{ID: "cherry", Name: "Cherry Studio", Paste: true,
		signs: func(p Place) []string { return []string{p.roaming("CherryStudio*")} },
		entry: streamable("streamableHttp")},
}

// httpURL is how Gemini CLI and what grew out of it want it.
func httpURL(url, token string) any {
	return struct {
		URL     string            `json:"httpUrl"`
		Headers map[string]string `json:"headers"`
	}{url, bearer(token)}
}

func Find(id string) *Program {
	i := slices.IndexFunc(Programs, func(p Program) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return &Programs[i]
}

// Found says whether the program seems to be on this computer.
func (p *Program) Found(at Place) bool {
	for _, s := range p.signs(at) {
		if strings.Contains(s, "*") {
			if m, _ := filepath.Glob(s); len(m) > 0 {
				return true
			}
		} else if _, err := os.Stat(s); err == nil {
			return true
		}
	}
	return false
}

// File is the one that holds the entry.
func (p *Program) File(at Place) string {
	if p.Bundle || p.Paste {
		return ""
	}
	return p.file(at)
}

// Entry is what goes into the file, for the user to read and to write.
func (p *Program) Entry(url, token string) string {
	if p.toml {
		// A question to the user may take two minutes, and a render longer; the
		// program would give up after one.
		return "[mcp_servers." + brand.ID + "]\nurl = " + tomlText(url) +
			"\nhttp_headers = { Authorization = " + tomlText("Bearer "+token) + " }\ntool_timeout_sec = 600"
	}
	if p.Paste {
		return whole(p.entry(url, token))
	}
	return Block(p.entry(url, token))
}

// Common is the entry that most programs understand, for one not listed here.
func Common(url, token string) string { return whole(streamable("http")(url, token)) }

func whole(entry any) string {
	return "{\n  \"" + group + "\": {\n    " + strings.ReplaceAll(Block(entry), "\n", "\n    ") + "\n  }\n}"
}

func Block(entry any) string {
	b, _ := json.MarshalIndent(entry, "", "  ")
	return "\"" + brand.ID + "\": " + string(b)
}

func tomlText(s string) string { b, _ := json.Marshal(s); return string(b) } // the same for plain text

var errFile = plugin.NewProblem("它的设置文件和平时的写法不一样，没敢动。可以点「别的 AI」复制连接信息，自己粘贴进去。",
	"Its settings file is written in an unusual way, so it was left alone. Choose “Another AI” to copy what it needs and paste it in yourself.")

func (p *Program) read(at Place) (path string, b []byte, mode fs.FileMode, err error) {
	path = p.file(at)
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // people keep these files elsewhere and link to them
	}
	b, err = os.ReadFile(path)
	mode = 0o600
	if errors.Is(err, os.ErrNotExist) {
		return path, nil, mode, nil
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return path, b, mode, err
}

// Now is the entry of our name that the program has, or empty.
func (p *Program) Now(at Place) (string, error) {
	if p.File(at) == "" {
		return "", nil
	}
	_, b, _, err := p.read(at)
	if err != nil {
		return "", err
	}
	return p.now(b)
}

func (p *Program) now(b []byte) (string, error) {
	if p.toml {
		return getTOML(b, "mcp_servers", brand.ID)
	}
	v, err := getJSON(b, p.group(), brand.ID)
	return string(v), err
}

// Connect puts the entry in place. What was there before is kept in backup.
func (p *Program) Connect(at Place, url, token, backup string) error {
	return p.change(at, backup, func(b []byte) ([]byte, error) {
		if p.toml {
			return putTOML(b, "mcp_servers", brand.ID, p.Entry(url, token))
		}
		return putJSON(b, p.group(), brand.ID, p.entry(url, token))
	})
}

// Disconnect takes our entry out, but not one with another token: that one is
// somebody else's work.
func (p *Program) Disconnect(at Place, token, backup string) error {
	return p.change(at, backup, func(b []byte) ([]byte, error) {
		if now, err := p.now(b); err != nil || now == "" || token == "" || !strings.Contains(now, token) {
			return nil, err
		}
		if p.toml {
			return cutTOML(b, "mcp_servers", brand.ID)
		}
		return cutJSON(b, p.group(), brand.ID)
	})
}

func (p *Program) change(at Place, backup string, f func([]byte) ([]byte, error)) error {
	path, b, mode, err := p.read(at)
	if err != nil {
		return err
	}
	out, err := f(b)
	if err != nil {
		return errors.Join(errFile, err)
	}
	if out == nil || string(out) == string(b) {
		return nil
	}
	if b != nil && backup != "" {
		if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(backup, b, 0o600); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return replace(path, b, out, mode)
}

var errMoved = plugin.NewProblem("它正好也在改自己的设置文件。再点一次。", "It was changing its settings file at the same moment. Try once more.")

// replace swaps the whole file at once, so that nobody reads half of it.
func replace(path string, was, now []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+brand.ID+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(now)
	if err = errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	if b, err := os.ReadFile(path); err == nil && string(b) != string(was) || err != nil && was != nil {
		return errMoved
	}
	for range 20 { // on Windows it cannot be done while someone reads the file
		if err = os.Rename(tmp.Name(), path); err == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}

var bearerRe = regexp.MustCompile(`Bearer [^"\\\s]+`)

// Mask hides tokens in a text for the page.
func Mask(s string) string { return bearerRe.ReplaceAllString(s, "Bearer ••••••••") }
