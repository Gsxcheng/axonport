package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Vars fills in ${…} in a manifest:
//
//	${dir}              the plugin's folder
//	${data}             a folder of its own for files the plugin writes
//	${set:key}          a setting
//	${env:NAME}         an environment variable
//	${file:path}        the first line of a file
//	${json:path#key}    a field of a JSON file
//
// A path may itself hold %NAME% or start with ~.
type Vars struct {
	Dir, Data string
	Settings  map[string]string // what the user filled in, taken literally
	Defaults  map[string]string // from the manifest; may hold variables other than ${set:…}
}

var varRe = regexp.MustCompile(`\$\{([a-z]+)(?::([^}]*))?\}`)
var pctRe = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_()]*)%`)

// ExpandPath fills in %NAME% and a leading ~.
func ExpandPath(p string) string {
	p = pctRe.ReplaceAllStringFunc(p, func(m string) string {
		if v, ok := os.LookupEnv(strings.Trim(m, "%")); ok {
			return v
		}
		return m
	})
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + p[1:]
		}
	}
	return filepath.FromSlash(p)
}

func (v Vars) one(kind, arg string) (string, error) {
	switch kind {
	case "dir":
		return v.Dir, nil
	case "data":
		return v.Data, os.MkdirAll(v.Data, 0o700)
	case "set":
		def, ok := v.Defaults[arg]
		if !ok {
			return "", fmt.Errorf("setting %q is not declared", arg)
		}
		if s := v.Settings[arg]; s != "" {
			return s, nil
		}
		return Vars{Dir: v.Dir, Data: v.Data}.Expand(def)
	case "env":
		return os.Getenv(arg), nil
	case "file":
		b, err := os.ReadFile(ExpandPath(arg))
		if err != nil {
			return "", &NotReady{Path: ExpandPath(arg)}
		}
		line, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		return strings.TrimSpace(line), nil
	case "json":
		file, key, ok := strings.Cut(arg, "#")
		if !ok {
			return "", fmt.Errorf("${json:%s} has no #key", arg)
		}
		b, err := os.ReadFile(ExpandPath(file))
		if err != nil {
			return "", &NotReady{Path: ExpandPath(file)}
		}
		var doc any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &doc); err != nil {
			return "", &NotReady{Path: ExpandPath(file)}
		}
		for _, part := range strings.Split(key, ".") {
			m, _ := doc.(map[string]any)
			if doc, ok = m[part]; !ok {
				return "", fmt.Errorf("%s has no field %q", filepath.Base(file), key)
			}
		}
		if f, ok := doc.(float64); ok {
			return fmt.Sprintf("%.0f", f), nil
		}
		return fmt.Sprint(doc), nil
	}
	return "", fmt.Errorf("unknown variable ${%s}", kind)
}

// NotReady means a file that another program writes is not there yet.
type NotReady struct{ Path string }

func (e *NotReady) Error() string { return "waiting for " + e.Path }

// Expand fills in one string.
func (v Vars) Expand(s string) (string, error) {
	var first error
	out := varRe.ReplaceAllStringFunc(s, func(m string) string {
		g := varRe.FindStringSubmatch(m)
		r, err := v.one(g[1], g[2])
		if err != nil && first == nil {
			first = err
		}
		return r
	})
	return out, first
}

// ExpandMap fills in every value.
func (v Vars) ExpandMap(in map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(in))
	for k, s := range in {
		r, err := v.Expand(s)
		if err != nil {
			return nil, err
		}
		out[k] = r
	}
	return out, nil
}

// ExpandCommand fills in a command. A relative cwd is inside the plugin folder.
func (v Vars) ExpandCommand(c Command) (Command, error) {
	var err error
	if c.Command, err = v.Expand(c.Command); err != nil {
		return c, err
	}
	args := make([]string, len(c.Args))
	for i, a := range c.Args {
		if args[i], err = v.Expand(a); err != nil {
			return c, err
		}
	}
	c.Args = args
	if c.Cwd, err = v.Expand(c.Cwd); err != nil {
		return c, err
	}
	if c.Cwd = ExpandPath(c.Cwd); !filepath.IsAbs(c.Cwd) {
		c.Cwd = filepath.Join(v.Dir, c.Cwd)
	}
	asWritten := c.Env
	if c.Env, err = v.ExpandMap(asWritten); err != nil {
		return c, err
	}
	// What the user left empty is not there at all: to many programs an empty
	// variable is a value, and not the same as none.
	for k, s := range asWritten {
		if c.Env[k] == "" && strings.HasPrefix(s, "${set:") {
			delete(c.Env, k)
		}
	}
	return c, nil
}
