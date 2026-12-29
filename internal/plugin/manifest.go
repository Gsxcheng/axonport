// Package plugin reads plugin folders. A plugin is a folder with a
// plugin.json; see docs/plugin-guide.md for the format.
package plugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

const ManifestName = "plugin.json"

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
var keyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

// Text is a string, or an object of strings by language ({"zh": …, "en": …}).
type Text map[string]string

func (t *Text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = Text{"": s}
		return nil
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		return errors.New(`text must be a string or an object like {"zh": "…", "en": "…"}`)
	}
	*t = m
	return nil
}

func (t Text) MarshalJSON() ([]byte, error) {
	if s, ok := t[""]; ok && len(t) == 1 {
		return json.Marshal(s)
	}
	return json.Marshal(map[string]string(t))
}

// Command is a program to start.
type Command struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Cwd     string            `json:"cwd,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// HTTP is an MCP server that already speaks Streamable HTTP.
type HTTP struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"` // an empty value is left out
	// RenewOn holds texts in a result that mean the server wants a new MCP
	// session. The call is then repeated once in a new one.
	RenewOn []string `json:"renewOn,omitempty"`
	// Pair names another computer that runs this program, paired with this
	// one. The address is then only shown: the link is made with the keys of
	// the pairing.
	Pair string `json:"pair,omitempty"`
}

// Setting is a value each user fills in. Secret values are stored encrypted
// where the system allows it and never shown again.
type Setting struct {
	Key      string `json:"key"`
	Label    Text   `json:"label"`
	Hint     Text   `json:"hint,omitempty"`
	Default  string `json:"default,omitempty"`
	Secret   bool   `json:"secret,omitempty"`
	Required bool   `json:"required,omitempty"`
}

// Need is a program that has to be installed first.
type Need struct {
	Command string            `json:"command"`
	Install map[string]string `json:"install,omitempty"` // by system
}

// Check is a local port worth watching, such as an add-on inside another app.
type Check struct {
	Name Text   `json:"name"`
	Port string `json:"port"`
	Hint Text   `json:"hint,omitempty"`
}

// Tools limits what is passed on. Patterns use * as a wildcard.
type Tools struct {
	Allow []string `json:"allow,omitempty"`
	Deny  []string `json:"deny,omitempty"`
}

type Manifest struct {
	Schema      int       `json:"schema"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	Description Text      `json:"description,omitempty"`
	Author      string    `json:"author,omitempty"`
	Homepage    string    `json:"homepage,omitempty"`
	License     string    `json:"license,omitempty"`
	Platforms   []string  `json:"platforms,omitempty"` // windows, macos, linux; empty means all
	Desktop     bool      `json:"desktop,omitempty"`   // needs a desktop, so not for servers
	Transport   string    `json:"transport"`           // stdio or http
	Run         *Command  `json:"run,omitempty"`
	HTTP        *HTTP     `json:"http,omitempty"`
	Needs       []Need    `json:"needs,omitempty"`
	Checks      []Check   `json:"checks,omitempty"`
	Settings    []Setting `json:"settings,omitempty"`
	Tools       Tools     `json:"tools,omitzero"`
	Access      []Rule    `json:"access,omitempty"`
}

// Plugin is a manifest together with where it was found.
type Plugin struct {
	Manifest
	Dir    string
	Digest string // of every file in the folder; a change asks for a new approval
}

// System names the current system the way manifests do.
func System() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

// Supported says whether the plugin runs on this system.
func (m *Manifest) Supported(headless bool) bool {
	if headless && m.Desktop {
		return false
	}
	return len(m.Platforms) == 0 || slices.Contains(m.Platforms, System())
}

func (m *Manifest) Validate() error {
	switch {
	case m.Schema != 1:
		return fmt.Errorf("schema is %d, this version reads 1", m.Schema)
	case !idRe.MatchString(m.ID):
		return errors.New("id must be lower-case letters, digits and hyphens, at most 40")
	case strings.TrimSpace(m.Name) == "":
		return errors.New("name is missing")
	}
	for _, p := range m.Platforms {
		if !slices.Contains([]string{"windows", "macos", "linux"}, p) {
			return fmt.Errorf("unknown platform %q", p)
		}
	}
	switch m.Transport {
	case "stdio":
		if m.Run == nil || m.Run.Command == "" {
			return errors.New("a stdio plugin needs run.command")
		}
		if m.HTTP != nil {
			return errors.New("a stdio plugin has no http section")
		}
	case "http":
		if m.HTTP == nil || m.HTTP.URL == "" {
			return errors.New("an http plugin needs http.url")
		}
		if m.Run != nil && m.Run.Command == "" {
			return errors.New("run.command is empty")
		}
	default:
		return fmt.Errorf("transport is %q, it must be stdio or http", m.Transport)
	}
	seen := map[string]bool{}
	for _, s := range m.Settings {
		if !keyRe.MatchString(s.Key) || seen[s.Key] {
			return fmt.Errorf("setting key %q is invalid or repeated", s.Key)
		}
		if s.Secret && s.Default != "" {
			return fmt.Errorf("secret setting %q must not have a default", s.Key)
		}
		seen[s.Key] = true
	}
	for _, pat := range append(slices.Clone(m.Tools.Allow), m.Tools.Deny...) {
		if _, err := path.Match(pat, ""); err != nil {
			return fmt.Errorf("tool pattern %q is invalid", pat)
		}
	}
	return checkRules(m.Access)
}

// ToolAllowed applies the allow and deny lists to one tool name.
func (m *Manifest) ToolAllowed(name string) bool {
	match := func(pats []string) bool {
		for _, p := range pats {
			if ok, _ := path.Match(p, name); ok {
				return true
			}
		}
		return false
	}
	if match(m.Tools.Deny) {
		return false
	}
	return len(m.Tools.Allow) == 0 || match(m.Tools.Allow)
}

// Parse reads and checks a manifest. Unknown fields are an error, so a typo
// shows up instead of being ignored.
func Parse(b []byte) (*Manifest, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var raw struct {
		JSONSchema string `json:"$schema"`
		Manifest
	}
	if err := d.Decode(&raw); err != nil {
		return nil, err
	}
	return &raw.Manifest, raw.Manifest.Validate()
}

// Load reads one plugin folder.
func Load(dir string) (*Plugin, error) {
	b, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return nil, err
	}
	m, err := Parse(b)
	if err != nil {
		return nil, err
	}
	sum, err := digest(dir)
	if err != nil {
		return nil, err
	}
	return &Plugin{Manifest: *m, Dir: dir, Digest: sum}, nil
}

var skipDirs = []string{".git", "node_modules", "__pycache__", ".venv"}

func digest(dir string) (string, error) {
	h := sha256.New()
	files, size := 0, int64(0)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a link or a special file, which a plugin folder must not hold", rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files, size = files+1, size+info.Size()
		if files > 2000 || size > 64<<20 {
			return errors.New("the plugin folder is too large (2000 files or 64 MB)")
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.ToSlash(rel), info.Size())
		_, err = io.Copy(h, f)
		return err
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

// Found is one folder under the plugins directory, readable or not.
type Found struct {
	Plugin *Plugin
	Folder string
	Err    error
}

// Scan lists the plugins in a directory. Folders that start with a dot are
// skipped; that is also where removed plugins go.
func Scan(root string) []Found {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []Found
	seen := map[string]string{}
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ManifestName)); err != nil {
			continue
		}
		p, err := Load(dir)
		if err == nil {
			if other, dup := seen[p.ID]; dup {
				err = fmt.Errorf("id %q is already used by the folder %s", p.ID, other)
				p = nil
			} else {
				seen[p.ID] = e.Name()
			}
		}
		out = append(out, Found{Plugin: p, Folder: e.Name(), Err: err})
	}
	return out
}
