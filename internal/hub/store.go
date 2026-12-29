package hub

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"hub.local/internal/brand"
	"hub.local/internal/dial"
	"hub.local/internal/plugin"
)

// PluginConfig is what the user decided about one plugin on this computer.
type PluginConfig struct {
	Autostart bool              `json:"autostart,omitempty"` // it ran when the user last looked
	Approved  string            `json:"approved,omitempty"`  // digest the user agreed to run
	Settings  map[string]string `json:"settings,omitempty"`
	// Access is the user's own level by tool. "*" is for the tools that neither
	// the user nor the plugin says anything about.
	Access map[string]plugin.Level `json:"access,omitempty"`
	// Always is what the user allowed for good, by tool: kinds of review.
	Always map[string][]string `json:"always,omitempty"`
	// Source is where the plugin came from, unless it came with the program.
	Source *Source `json:"source,omitempty"`
	// Despite names the warning of the market that the user started it despite of.
	Despite string `json:"despite,omitempty"`
	// Connections are AIs with a token of their own.
	Connections []Connection `json:"connections,omitempty"`
	// Handed names the AIs connected to every plugin whose ordinary calls to
	// this one are left to their own reviewer.
	Handed []string `json:"handed,omitempty"`
	// Project is the folder that its program is kept in.
	Project *Project `json:"project,omitempty"`
}

type configFile struct {
	PublicBase string                   `json:"publicBase,omitempty"`
	RootPlugin string                   `json:"rootPlugin,omitempty"`
	Seeded     bool                     `json:"seeded,omitempty"`
	Shown      bool                     `json:"shown,omitempty"` // the page was opened once
	Network    dial.Settings            `json:"network,omitzero"`
	Off        []string                 `json:"off,omitempty"` // features that the user does not want
	AIs        []AI                     `json:"ais,omitempty"`
	Welcomed   bool                     `json:"welcomed,omitempty"` // the guide for the first time is done with
	Plugins    map[string]*PluginConfig `json:"plugins,omitempty"`
}

type secretFile struct {
	Tokens   map[string]string            `json:"tokens,omitempty"`
	Settings map[string]map[string]string `json:"settings,omitempty"`
}

// Store keeps the configuration and, in a file of their own, the secrets.
type Store struct {
	dir string
	mu  sync.Mutex
	cfg configFile
	sec secretFile
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	if err := readJSON(filepath.Join(dir, "config.json"), &s.cfg); err != nil {
		return nil, errors.New("config.json: " + err.Error())
	}
	if err := readJSON(filepath.Join(dir, "secrets.json"), &s.sec); err != nil {
		return nil, errors.New("secrets.json: " + err.Error())
	}
	if s.cfg.Plugins == nil {
		s.cfg.Plugins = map[string]*PluginConfig{}
	}
	if s.sec.Tokens == nil {
		s.sec.Tokens = map[string]string{}
	}
	if s.sec.Settings == nil {
		s.sec.Settings = map[string]map[string]string{}
	}
	return s, nil
}

func (s *Store) save() error { return writeJSON(filepath.Join(s.dir, "config.json"), s.cfg) }
func (s *Store) saveSecrets() error {
	return writeJSON(filepath.Join(s.dir, "secrets.json"), s.sec)
}

func (s *Store) plugin(id string) *PluginConfig {
	p := s.cfg.Plugins[id]
	if p == nil {
		p = &PluginConfig{}
		s.cfg.Plugins[id] = p
	}
	return p
}

// Plugin returns a copy.
func (s *Store) Plugin(id string) PluginConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.cfg.Plugins[id]; p != nil {
		return *p
	}
	return PluginConfig{}
}

func (s *Store) Update(id string, f func(*PluginConfig)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s.plugin(id))
	return s.save()
}

func seal(text string) (string, error) {
	b, ok, err := protect([]byte(text))
	if err != nil {
		return "", err
	}
	if !ok {
		return "plain:" + text, nil
	}
	return "dpapi:" + base64.StdEncoding.EncodeToString(b), nil
}

func unseal(s string) (string, error) {
	if v, ok := strings.CutPrefix(s, "plain:"); ok {
		return v, nil
	}
	v, ok := strings.CutPrefix(s, "dpapi:")
	if !ok {
		return "", errors.New("unknown secret format")
	}
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return "", err
	}
	b, err = unprotect(b)
	return string(b), err
}

func envName(parts ...string) string {
	return brand.Env + strings.ToUpper(strings.ReplaceAll(strings.Join(parts, "_"), "-", "_"))
}

// Token returns the plugin's bearer token and makes one when there is none.
// <brand.Env>TOKEN_<ID> takes its place where it is set.
func (s *Store) Token(id string) (string, error) {
	if v := os.Getenv(envName("TOKEN", id)); len(v) >= 32 {
		return v, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.sec.Tokens[id]; ok {
		return unseal(v)
	}
	return s.newToken(id, "")
}

// tokens lists every plugin's token that is in use, to keep them out of records.
func (s *Store) tokens() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for id, v := range s.sec.Tokens {
		if t, err := unseal(v); err == nil && t != "" {
			out = append(out, t)
		}
		if t := os.Getenv(envName("TOKEN", id)); len(t) >= 32 {
			out = append(out, t)
		}
	}
	return out
}

// ResetToken makes a new token; the old one stops working at once.
func (s *Store) ResetToken(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.newToken(id, "")
}

func (s *Store) newToken(id, use string) (string, error) {
	if use == "" {
		b := make([]byte, 36)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		use = base64.RawURLEncoding.EncodeToString(b)
	}
	v, err := seal(use)
	if err != nil {
		return "", err
	}
	s.sec.Tokens[id] = v
	return use, s.saveSecrets()
}

// Settings returns what the user filled in, secret values included.
// <brand.Env>SET_<ID>_<KEY> takes the place of a stored value.
func (s *Store) Settings(id string, keys []string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	if p := s.cfg.Plugins[id]; p != nil {
		for k, v := range p.Settings {
			out[k] = v
		}
	}
	for k, v := range s.sec.Settings[id] {
		text, err := unseal(v)
		if err != nil {
			return nil, errors.New("cannot read the secret setting " + k + ": " + err.Error())
		}
		out[k] = text
	}
	for _, k := range keys {
		if v := os.Getenv(envName("SET", id, k)); v != "" {
			out[k] = v
		}
	}
	return out, nil
}

// SetSetting stores one value; an empty one goes back to the default.
func (s *Store) SetSetting(id, key, value string, secret bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if secret {
		m := s.sec.Settings[id]
		if m == nil {
			m = map[string]string{}
			s.sec.Settings[id] = m
		}
		delete(m, key)
		if value != "" {
			v, err := seal(value)
			if err != nil {
				return err
			}
			m[key] = v
		}
		return s.saveSecrets()
	}
	p := s.plugin(id)
	next := map[string]string{} // Plugin hands out the old map, so replace it
	for k, v := range p.Settings {
		next[k] = v
	}
	delete(next, key)
	if value != "" {
		next[key] = value
	}
	p.Settings = next
	return s.save()
}

// Forget drops everything kept about a plugin.
func (s *Store) Forget(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cfg.Plugins, id)
	maps.DeleteFunc(s.sec.Tokens, func(k, _ string) bool { return k == id || strings.HasPrefix(k, connKey(id, "")) })
	delete(s.sec.Settings, id)
	if s.cfg.RootPlugin == id {
		s.cfg.RootPlugin = ""
	}
	return errors.Join(s.save(), s.saveSecrets())
}

func (s *Store) Global() (publicBase, rootPlugin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.PublicBase, s.cfg.RootPlugin
}

func (s *Store) SetGlobal(publicBase, rootPlugin string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.PublicBase, s.cfg.RootPlugin = publicBase, rootPlugin
	return s.save()
}

func (s *Store) Network() dial.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Network
}

// SetNetwork stores how to reach the internet, and uses it from now on.
func (s *Store) SetNetwork(n dial.Settings) error {
	n, err := dial.Clean(n)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Network = n
	dial.Set(n)
	return s.save()
}

// First says, once, that the page has never been opened on this computer.
func (s *Store) First() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Shown {
		return false
	}
	s.cfg.Shown = true
	return s.save() == nil
}

// LocalFile is an optional file beside the program that fills in the first
// start: values that belong to one computer and not to the project.
type LocalFile struct {
	PublicBase string                       `json:"publicBase"`
	RootPlugin string                       `json:"rootPlugin"`
	Settings   map[string]map[string]string `json:"settings"`
	// ImportTokens names files that hold a token used before, by plugin.
	ImportTokens map[string]string `json:"importTokens"`
}

// Seed takes over the local file, once.
func (s *Store) Seed(path string, expand func(string) string) error {
	var l LocalFile
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Seeded {
		return nil
	}
	if err := readJSON(path, &l); err != nil {
		return errors.New(filepath.Base(path) + ": " + err.Error())
	}
	s.cfg.PublicBase, s.cfg.RootPlugin, s.cfg.Seeded = l.PublicBase, l.RootPlugin, true
	for id, m := range l.Settings {
		p := s.plugin(id)
		if p.Settings == nil {
			p.Settings = m
		}
	}
	for id, file := range l.ImportTokens {
		b, err := os.ReadFile(expand(file))
		if tok := strings.TrimSpace(string(b)); err == nil && len(tok) >= 32 && s.sec.Tokens[id] == "" {
			if _, err := s.newToken(id, tok); err != nil {
				return err
			}
		}
	}
	return s.save()
}
