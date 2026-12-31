package hub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hub.local/internal/fetch"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
	"hub.local/internal/proc"
)

// Source says where a plugin came from, so that it can be brought up to date.
type Source struct {
	Kind   string `json:"kind"` // text, zip, folder, git, builtin, registry
	URL    string `json:"url,omitempty"`
	Commit string `json:"commit,omitempty"`
}

// Preview is what the user sees before a plugin is put in place. Nothing of it
// has run, and nothing runs before Install is called with the same digest.
type Preview struct {
	Details
	Stage       string        `json:"stage"`
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description plugin.Text   `json:"description,omitempty"`
	From        Source        `json:"from"`
	Files       int           `json:"files"`
	Loose       bool          `json:"loose"` // fetches the newest version at every start
	Settings    []SettingView `json:"settings"`
	Missing     []NeedView    `json:"missing"`
	Supported   bool          `json:"supported"`
	Replaces    *Replaced     `json:"replaces,omitempty"`
	Same        bool          `json:"same"`              // already in place, file for file
	Choices     []Choice      `json:"choices,omitempty"` // several plugins: ask Choose for one
}

// Replaced describes the plugin that is there now.
type Replaced struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Command []string `json:"command,omitempty"` // when it is another one
	Moved   bool     `json:"moved"`             // the new one comes from somewhere else
	Same    bool     `json:"same"`              // what it runs and may do is as the user agreed to
}

type Choice struct {
	Path        string      `json:"path"`
	Name        string      `json:"name"`
	Description plugin.Text `json:"description,omitempty"`
	Shelf       string      `json:"shelf,omitempty"`
	Icon        string      `json:"icon,omitempty"` // see icons.go
}

type stage struct {
	dir     string // everything that came in; removed as a whole
	choices []Choice
	plug    *plugin.Plugin
	from    Source
	values  map[string]string
	made    time.Time
}

const stageFor = 30 * time.Minute

func (h *Hub) stagesDir() string { return filepath.Join(h.opt.PluginsDir, ".new") }

// newStage makes an empty folder beside the plugins, so that moving it into
// place later is one step. Folders with a dot are never scanned.
func (h *Hub) newStage(from Source) (string, *stage, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	key := hex.EncodeToString(b)
	s := &stage{dir: filepath.Join(h.stagesDir(), key), from: from, made: time.Now()}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", nil, err
	}
	h.stageMu.Lock()
	defer h.stageMu.Unlock()
	for k, old := range h.stages {
		if time.Since(old.made) > stageFor {
			delete(h.stages, k)
			os.RemoveAll(old.dir)
		}
	}
	h.stages[key] = s
	return key, s, nil
}

func (h *Hub) stage(key string) (*stage, error) {
	h.stageMu.Lock()
	defer h.stageMu.Unlock()
	if s := h.stages[key]; s != nil {
		return s, nil
	}
	return nil, plugin.NewProblem("等得太久，已经取消了。重新加一次。", "This took too long and was dropped. Add it again.")
}

// Discard forgets a plugin that was not put in place.
func (h *Hub) Discard(key string) error {
	h.stageMu.Lock()
	defer h.stageMu.Unlock()
	if s := h.stages[key]; s != nil {
		delete(h.stages, key)
		return os.RemoveAll(s.dir)
	}
	return nil
}

// PrepareText makes a plugin from a command or from another client's settings.
// With an id it changes the command of that plugin and keeps the rest.
func (h *Hub) PrepareText(text, name, id string) (*Preview, error) {
	m, values, err := plugin.FromText(text)
	if err != nil {
		return nil, err
	}
	keep := ""
	if id != "" {
		r, err := h.runner(id)
		if err != nil {
			return nil, err
		}
		old, err := plugin.Load(r.dir())
		if err != nil {
			return nil, err
		}
		if old.Run == nil || m.Run == nil {
			return nil, plugin.NewProblem("这里只能改要运行的命令。换成别的就新加一个。", "Only the command can be changed here. Add another plugin for anything else.")
		}
		next := old.Manifest
		run := *old.Run
		run.Command, run.Args = m.Run.Command, m.Run.Args
		next.Run, next.Needs = &run, m.Needs
		for _, s := range m.Settings {
			if !slices.ContainsFunc(next.Settings, func(o plugin.Setting) bool { return o.Key == s.Key }) {
				next.Settings = append(slices.Clone(next.Settings), s)
			}
		}
		m, keep = &next, old.Dir
	} else {
		if name = strings.TrimSpace(name); name != "" {
			m.Name = name
			if x := plugin.ID(name); x != "" {
				m.ID = x
			}
		}
		for n, base := 2, m.ID; h.Has(m.ID); n++ {
			m.ID = fmt.Sprintf("%s-%d", base, n)
		}
	}
	return h.prepare(Source{Kind: "text"}, "", values, func(dir string) (string, error) {
		if keep != "" { // the other files of the plugin whose command changes
			if err := os.CopyFS(dir, os.DirFS(keep)); err != nil {
				return "", err
			}
		}
		b, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return "", err
		}
		return "", os.WriteFile(filepath.Join(dir, plugin.ManifestName), append(b, '\n'), 0o644)
	})
}

// Command is a plugin's command as one line, to change it.
func (h *Hub) Command(id string) (string, error) {
	r, err := h.runner(id)
	if err != nil {
		return "", err
	}
	p, err := plugin.Load(r.dir())
	if err != nil || p.Run == nil {
		return "", errors.Join(err, errors.New("no command"))
	}
	return plugin.Join(append([]string{p.Run.Command}, p.Run.Args...)), nil
}

// PrepareFiles takes the files of a zip or a folder that add writes.
func (h *Hub) PrepareFiles(kind string, add func(*fetch.Folder) error) (*Preview, error) {
	return h.prepare(Source{Kind: kind}, "", nil, func(dir string) (string, error) { return "", add(fetch.NewFolder(dir)) })
}

// PrepareGit downloads a plugin from a Git address.
func (h *Hub) PrepareGit(ctx context.Context, address string) (*Preview, error) {
	a, err := fetch.ParseAddress(address)
	if err != nil {
		return nil, err
	}
	return h.prepare(Source{Kind: "git", URL: a.String()}, a.Path, nil, func(dir string) (string, error) { return fetch.Get(ctx, a, dir) })
}

// PrepareBuiltin takes one of the plugins that come with the program.
func (h *Hub) PrepareBuiltin(id string) (*Preview, error) {
	if h.opt.Builtin == nil || !fs.ValidPath(id) || id == "." || strings.Contains(id, "/") {
		return nil, errors.New("no such plugin")
	}
	sub, err := fs.Sub(h.opt.Builtin, id)
	if err != nil {
		return nil, err
	}
	return h.prepare(Source{Kind: "builtin"}, "", nil, func(dir string) (string, error) { return "", os.CopyFS(dir, sub) })
}

// Builtin lists the plugins that come with the program and are not in place.
func (h *Hub) Builtin() []Choice {
	out := []Choice{}
	if h.opt.Builtin == nil {
		return out
	}
	found, _ := fs.Glob(h.opt.Builtin, "*/"+plugin.ManifestName)
	for _, f := range found {
		b, err := fs.ReadFile(h.opt.Builtin, f)
		if err != nil {
			continue
		}
		if m, err := plugin.Parse(b); err == nil && !h.Has(m.ID) && m.Supported(h.opt.Headless) {
			out = append(out, Choice{path.Dir(f), m.Name, m.Description, market.Kind(m), ourLook(path.Base(path.Dir(f)), market.Repository(m.Homepage), 0)})
		}
	}
	return out
}

func (h *Hub) builtin(id string) bool {
	if h.opt.Builtin == nil {
		return false
	}
	_, err := fs.Stat(h.opt.Builtin, id+"/"+plugin.ManifestName)
	return err == nil
}

// PrepareUpdate looks at a plugin's Git address again.
func (h *Hub) PrepareUpdate(ctx context.Context, id string) (*Preview, error) {
	if !h.Has(id) {
		return nil, errors.New("no such plugin")
	}
	from := h.store.Plugin(id).Source
	if from != nil && from.Kind == registered {
		return h.PrepareCatalogue(ctx, from.URL)
	}
	if from == nil || from.Kind != "git" {
		return nil, plugin.NewProblem("这个插件不是从 Git 地址装的，用新文件或新命令更新它。", "This plugin did not come from a Git address. Update it with new files or a new command.")
	}
	v, err := h.PrepareGit(ctx, from.URL)
	if err != nil {
		return nil, err
	}
	if len(v.Choices) > 0 {
		for _, c := range v.Choices {
			if x, err := h.Choose(v.Stage, c.Path); err == nil && x.ID == id {
				return x, nil
			}
		}
	} else if v.ID == id {
		return v, nil
	}
	h.Discard(v.Stage)
	return nil, plugin.NewProblem("那个地址里已经没有这个插件了。", "That address no longer holds this plugin.")
}

func (h *Hub) prepare(from Source, only string, values map[string]string, fill func(dir string) (string, error)) (*Preview, error) {
	key, s, err := h.newStage(from)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Preview, error) { h.Discard(key); return nil, err }
	s.values = values
	if s.from.Commit, err = fill(s.dir); err != nil {
		return fail(err)
	}
	found, err := fetch.Plugins(s.dir, only)
	if err != nil {
		return fail(err)
	}
	if len(found) == 1 {
		v, err := h.Choose(key, found[0])
		if err != nil {
			return fail(err)
		}
		return v, nil
	}
	for _, p := range found {
		if b, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(p), plugin.ManifestName)); err == nil {
			if m, err := plugin.Parse(b); err == nil {
				s.choices = append(s.choices, Choice{Path: p, Name: m.Name, Description: m.Description})
			}
		}
	}
	if len(s.choices) == 0 {
		return fail(plugin.NewProblem("里面的插件都读不出来。", "None of the plugins in it can be read."))
	}
	return &Preview{Stage: key, From: s.from, Choices: s.choices}, nil
}

// Choose picks one of the plugins that came in, and shows it.
func (h *Hub) Choose(key, at string) (*Preview, error) {
	s, err := h.stage(key)
	if err != nil {
		return nil, err
	}
	if s.choices != nil && !slices.ContainsFunc(s.choices, func(c Choice) bool { return c.Path == at }) {
		return nil, errors.New("no such plugin")
	}
	p, err := plugin.Load(filepath.Join(s.dir, filepath.FromSlash(at)))
	if err != nil {
		return nil, plugin.NewProblem("这个插件的 plugin.json 有问题："+err.Error(), "There is something wrong with this plugin's plugin.json: "+err.Error())
	}
	h.stageMu.Lock()
	s.plug = p
	from := s.from
	h.stageMu.Unlock()
	v := &Preview{Details: approval(p).Details, Stage: key, ID: p.ID, Name: p.Name, Description: p.Description, From: from,
		Loose: p.Loose(), Supported: p.Supported(h.opt.Headless), Settings: []SettingView{}, Missing: missing(p)}
	if h.opt.Market != nil && from.Kind == "git" {
		v.Withdrawn = h.opt.Market.Why(from.URL, from.Commit)
	}
	filepath.WalkDir(p.Dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			v.Files++
		}
		return nil
	})
	have, _ := h.store.Settings(p.ID, nil)
	for _, x := range p.Settings {
		sv := SettingView{Setting: x, Set: s.values[x.Key] != "" || have[x.Key] != ""}
		if !x.Secret {
			if sv.Value = s.values[x.Key]; sv.Value == "" {
				sv.Value = have[x.Key]
			}
		}
		v.Settings = append(v.Settings, sv)
	}
	if r, err := h.runner(p.ID); err == nil {
		r.mu.Lock()
		old := r.plug
		r.mu.Unlock()
		v.Replaces = &Replaced{Name: old.Name, Version: old.Version}
		if a := approval(old); !slices.Equal(a.Command, v.Command) || a.URL != v.URL {
			if v.Replaces.Command = a.Command; a.URL != "" {
				v.Replaces.Command = append(slices.Clone(a.Command), a.URL)
			}
		}
		was := h.store.Plugin(p.ID).Source
		if was == nil && h.builtin(p.ID) {
			was = &Source{Kind: "builtin"}
		}
		v.Replaces.Same = agreed(approval(old), v)
		v.Replaces.Moved = from.Kind != "text" && was != nil && (was.Kind != from.Kind || was.URL != from.URL)
		// The same files from a Git address are worth taking: they can be updated from it.
		v.Same = old.Digest == p.Digest && !(from.Kind == "git" && v.Replaces.Moved)
	}
	return v, nil
}

// agreed says whether a new version runs the same thing, with no more rights
// and nothing new to fill in.
func agreed(old *NeedsApproval, v *Preview) bool {
	return slices.Equal(old.Command, v.Command) && old.URL == v.URL && maps.Equal(old.Env, v.Env) &&
		v.Withdrawn == nil && slices.Equal(old.Free, v.Free) && slices.Equal(old.Auto, v.Auto) && len(v.Missing) == 0 && v.Supported &&
		!slices.ContainsFunc(v.Settings, func(s SettingView) bool { return s.Required && !s.Set && s.Default == "" })
}

// approval is what a plugin would run, for the user to agree to.
func approval(p *plugin.Plugin) *NeedsApproval {
	n := &NeedsApproval{Details{Digest: p.Digest, Folder: p.Dir, Source: p.Homepage, License: p.License, Version: p.Version}}
	if p.Run != nil {
		n.Command, n.Env = append([]string{p.Run.Command}, p.Run.Args...), p.Run.Env
	}
	if p.HTTP != nil {
		n.URL = p.HTTP.URL
	}
	for _, r := range p.Access {
		if r.Level == plugin.Allow {
			n.Free = append(n.Free, r.Tools...)
		} else if r.Level == plugin.Auto {
			n.Auto = append(n.Auto, r.Tools...)
		}
	}
	return n
}

func missing(p *plugin.Plugin) (out []NeedView) {
	for _, n := range p.Needs {
		if _, err := proc.Look(n.Command); err != nil {
			out = append(out, NeedView{n.Command, n.Install[plugin.System()]})
		}
	}
	return out
}

// Install puts a plugin in place that the user has seen and agreed to, and
// starts it. One with the same id moves to .removed; its token, settings and
// permissions stay. digest is of what the user saw.
func (h *Hub) Install(key, digest string, values map[string]string) (string, error) {
	h.installMu.Lock()
	defer h.installMu.Unlock()
	s, err := h.stage(key)
	if err != nil {
		return "", err
	}
	if s.plug == nil {
		return "", errors.New("choose a plugin first")
	}
	p, err := plugin.Load(s.plug.Dir)
	if err != nil {
		return "", err
	}
	if digest == "" || p.Digest != digest || p.ID != s.plug.ID {
		return "", plugin.NewProblem("文件在你看过之后变了，没有安装。重新加一次。", "The files changed after you saw them, so nothing was installed. Add it again.")
	}
	id := p.ID
	all := map[string]string{}
	for _, x := range p.Settings {
		if v := strings.TrimSpace(values[x.Key]); v != "" {
			all[x.Key] = v
		} else if v := s.values[x.Key]; v != "" {
			all[x.Key] = v
		}
	}
	to, back := filepath.Join(h.opt.PluginsDir, id), ""
	if r, err := h.runner(id); err == nil {
		r.stop()
		to = r.dir()
		if back, err = h.putAway(to); err != nil {
			return "", err
		}
	}
	for n, base := 2, to; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
			break
		}
		to = fmt.Sprintf("%s-%d", base, n)
	}
	if err := move(p.Dir, to); err != nil {
		if back != "" {
			move(back, filepath.Join(h.opt.PluginsDir, id))
		}
		h.Rescan()
		return "", err
	}
	h.Discard(key)
	from := s.from
	if from.Kind == "builtin" {
		err = h.store.Update(id, func(c *PluginConfig) { c.Approved, c.Source = digest, nil })
	} else {
		err = h.store.Update(id, func(c *PluginConfig) { c.Approved, c.Source = digest, &from })
	}
	h.Rescan()
	if err == nil {
		err = h.SetSettings(id, all)
	}
	if err != nil {
		return id, err
	}
	if !p.Supported(h.opt.Headless) {
		return id, nil
	}
	return id, h.Start(id, digest)
}

// putAway moves a plugin's folder to .removed and returns its new place.
func (h *Hub) putAway(dir string) (string, error) {
	bin := filepath.Join(h.opt.PluginsDir, ".removed")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(bin, filepath.Base(dir)+"-"+time.Now().Format("20060102-150405"))
	to := base
	for n := 2; ; n++ {
		if _, err := os.Lstat(to); err != nil {
			break
		}
		to = fmt.Sprintf("%s-%d", base, n)
	}
	return to, move(dir, to)
}

// move renames a folder. On Windows a virus scanner may hold a file in it for
// a moment.
func move(from, to string) (err error) {
	for i := range 12 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(i+1) * 50 * time.Millisecond)
	}
	return err
}
