package plugin

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Registered is an entry of the official MCP Registry, a server.json, with what
// is needed to run it here.
type Registered struct {
	Name        string `json:"name"` // io.github.someone/tool or com.example/tool
	Title       string `json:"title"`
	Description string `json:"description"`
	Website     string `json:"websiteUrl"`
	Repository  struct {
		URL string `json:"url"`
	} `json:"repository"`
	Packages []Package `json:"packages"`
}

// Package is one way to get such a server.
type Package struct {
	Kind      string `json:"registryType"` // npm, pypi, oci …
	Base      string `json:"registryBaseUrl"`
	ID        string `json:"identifier"`
	Version   string `json:"version"`
	Transport struct {
		Type string `json:"type"`
	} `json:"transport"`
	Launcher []Input `json:"runtimeArguments"` // for npx or uvx
	Args     []Input `json:"packageArguments"`
	Env      []Input `json:"environmentVariables"`
}

// Input is an argument or an environment variable, given or to be filled in.
type Input struct {
	Type        string `json:"type"` // named or positional, for arguments
	Name        string `json:"name"`
	Description string `json:"description"`
	Value       string `json:"value"`
	Default     any    `json:"default"`
	Hint        string `json:"valueHint"`
	Required    bool   `json:"isRequired"`
	Secret      bool   `json:"isSecret"`
}

var (
	npmRe   = regexp.MustCompile(`^(@[a-z0-9~][a-z0-9._~-]*/)?[a-z0-9~][a-z0-9._~-]*$`)
	pypiRe  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	exactRe = regexp.MustCompile(`^[0-9]+(\.[0-9A-Za-z]+)*([-+][0-9A-Za-z.+-]+)?$`)
	envRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	flagRe  = regexp.MustCompile(`^--?[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	wantRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(\[[A-Za-z0-9,._-]*\])?([<>=!~]=?[0-9A-Za-z.*]+(,[<>=!~]=?[0-9A-Za-z.*]+)*)?$`)
	// Flags that only say how the server is to talk. Entries often list them
	// without saying that they take no value.
	bareRe = regexp.MustCompile(`^--?(mcp|stdio|mcp-stdio|mcp-server|serve|start)$`)
)

var errOther = errors.New("this program cannot start it")

const maxInputs = 30 // more nobody would fill in

// FromRegistry makes a plugin from an entry, with the version that it names. It
// gives the package that is used too. Everything that a stranger wrote goes in
// as it is or not at all: the command that people see is the one that runs.
func FromRegistry(r Registered) (*Manifest, Package, error) {
	for _, p := range r.Packages {
		if m, err := fromPackage(r, p); err == nil {
			return m, p, nil
		}
	}
	return nil, Package{}, errOther
}

func fromPackage(r Registered, p Package) (*Manifest, error) {
	if p.Transport.Type != "stdio" || !exactRe.MatchString(p.Version) || len(p.Env)+len(p.Args) > 3*maxInputs {
		return nil, errOther
	}
	base := strings.TrimRight(p.Base, "/")
	d := &draft{Values: map[string]string{}}
	d.Schema, d.Version, d.Transport = 1, p.Version, "stdio"
	switch {
	case p.Kind == "npm" && npmRe.MatchString(p.ID) && (base == "" || base == "https://registry.npmjs.org"):
		for _, a := range p.Launcher {
			if v := a.Name + a.Value; v != "-y" && v != "--yes" { // what else there is means something else than this package
				return nil, errOther
			}
		}
		d.Run = &Command{Command: "npx", Args: []string{"-y", p.ID + "@" + p.Version}}
	case p.Kind == "pypi" && pypiRe.MatchString(p.ID) && (base == "" || base == "https://pypi.org"):
		d.Run = &Command{Command: "uvx"}
		for _, a := range p.Launcher {
			if a.Name != "--python" && a.Name != "--with" || !wantRe.MatchString(a.Value) {
				return nil, errOther
			}
			d.Run.Args = append(d.Run.Args, a.Name, a.Value)
		}
		d.Run.Args = append(d.Run.Args, p.ID+"=="+p.Version)
	default:
		return nil, errOther
	}
	for _, a := range p.Args {
		if err := d.argument(a); err != nil {
			return nil, err
		}
	}
	for _, e := range p.Env {
		if err := d.variable(e); err != nil {
			return nil, err
		}
	}
	if len(d.Settings) > maxInputs {
		return nil, errOther
	}
	_, last, _ := strings.Cut(r.Name, "/")
	if d.Name = strings.TrimSpace(r.Title); d.Name == "" && last != "" {
		d.Name = tidy(last)
	}
	d.Author = Publisher(r.Name)
	if r.Description != "" {
		d.Description = Text{"": r.Description}
	}
	for _, u := range []string{r.Repository.URL, r.Website} {
		if d.Homepage == "" && strings.HasPrefix(u, "https://") {
			d.Homepage = u
		}
	}
	if err := d.finish(); err != nil {
		return nil, err
	}
	if last != "" {
		if id := ID(tidy(last)); id != "" { // shorter than what the title gives
			d.ID = id
		}
	}
	return &d.Manifest, nil
}

// Publisher is who the registry knows as the owner of a name: an account on
// GitHub, or a domain.
func Publisher(name string) string {
	space, _, _ := strings.Cut(name, "/")
	if who, ok := strings.CutPrefix(space, "io.github."); ok {
		return who
	}
	parts := strings.Split(space, ".")
	slices.Reverse(parts)
	return strings.Join(parts, ".")
}

// fixed says whether a text can stand in a command as it is. Ours are filled in
// where they say ${…}, and theirs must not reach that.
func fixed(s string) bool {
	return !strings.Contains(s, "${") && len(s) <= 1000 && !strings.ContainsFunc(s, unicode.IsControl)
}

// blank makes a setting for something that the user fills in.
func (d *draft) blank(in Input, name string) (string, error) {
	def := ""
	switch v := in.Default.(type) {
	case string:
		def = v
	case bool, float64:
		def = fmt.Sprint(v)
	}
	if !fixed(def) {
		return "", errOther
	}
	secret := in.Secret || def == "" && secretRe.MatchString(name)
	if secret {
		def = ""
	}
	ref := d.setting(name, "", secret, in.Required && def == "")
	s := &d.Settings[len(d.Settings)-1]
	s.Default = def
	if in.Description != "" {
		s.Hint = Text{"": in.Description}
	}
	return ref, nil
}

func (d *draft) argument(a Input) error {
	named := a.Type == "named"
	if named && !flagRe.MatchString(a.Name) || !named && a.Type != "positional" || !fixed(a.Value) {
		return errOther
	}
	if strings.ContainsAny(a.Value, "{}") && !strings.HasPrefix(strings.TrimSpace(a.Value), "{\"") {
		return errOther // to be put together from parts
	}
	v := a.Value
	switch {
	case v != "":
	case named && bareRe.MatchString(a.Name):
		d.Run.Args = append(d.Run.Args, a.Name)
		return nil
	case !a.Required: // the server has its own idea of it
		return nil
	default:
		name := strings.TrimLeft(a.Name, "-")
		if name == "" {
			name = a.Hint
		}
		if name == "" || len(name) > 60 {
			name = "value"
		}
		var err error
		if v, err = d.blank(a, name); err != nil {
			return err
		}
	}
	if named {
		d.Run.Args = append(d.Run.Args, a.Name)
	}
	d.Run.Args = append(d.Run.Args, v)
	return nil
}

func (d *draft) variable(e Input) error {
	if !envRe.MatchString(e.Name) || !fixed(e.Value) || strings.ContainsAny(e.Value, "{}") {
		return errOther
	}
	v := e.Value
	if v == "" {
		var err error
		if v, err = d.blank(e, e.Name); err != nil {
			return err
		}
	}
	if d.Run.Env == nil {
		d.Run.Env = map[string]string{}
	}
	d.Run.Env[e.Name] = v
	return nil
}
