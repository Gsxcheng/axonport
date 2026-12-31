// Package hub ties plugins, their settings and their connections together.
package hub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hub.local/internal/bin"
	"hub.local/internal/blender"
	"hub.local/internal/brand"
	"hub.local/internal/bridge"
	"hub.local/internal/cage"
	"hub.local/internal/dial"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

type Options struct {
	Version    string
	DataDir    string
	PluginsDir string
	Headless   bool
	Builtin    fs.FS          // the plugins that come with the program, one folder each
	AskTimeout time.Duration  // changed only by tests
	Market     *market.Client // may be nil
	Catalogue  *market.Shelf  // may be nil
	// Reads names tools of the plugins that come with this program that only
	// read, where their servers do not say so.
	Reads map[string][]string
	Own   fs.FS // our repository's market folder, for listings that name no commit
	// OnFiles names plugins of our market that work on files and do nothing
	// else that would be worth a question.
	OnFiles []string
	Fence   Fence // keeps programs in a project folder; nil where that is not possible
	// Bin is what the folder in a project is called that takes what an AI
	// wants to delete.
	Bin string
	// Jobs keeps the commands of another computer in their folder, when this
	// one works for it; nil where that is not possible.
	Jobs Fence
}

type Hub struct {
	opt   Options
	store *Store
	Log   *Log

	mu       sync.Mutex
	runners  map[string]*runner
	broken   []Broken
	mcpErr   string
	mcpAddr  string
	denied   atomic.Int64
	asks     asks
	calls    *calls
	used     used
	made     *made
	projects projects
	pair     *pairing // another computer of the user's

	stageMu   sync.Mutex
	stages    map[string]*stage // plugins that the user looks at before they are put in place
	installMu sync.Mutex

	updates updates // of plugins, found at their Git addresses

	icons  *icons
	other  bridge.Signal // fires when AIs may see other tools
	places places
}

// Broken is a plugin folder that could not be read.
type Broken struct {
	Folder string `json:"folder"`
	Error  string `json:"error"`
}

func New(opt Options) (*Hub, error) {
	st, err := OpenStore(opt.DataDir)
	if err != nil {
		return nil, err
	}
	dial.Set(st.Network())
	h := &Hub{opt: opt, store: st, runners: map[string]*runner{}, stages: map[string]*stage{}, made: openMade(opt.DataDir),
		calls: openCalls(filepath.Join(opt.DataDir, "logs")), Log: NewLog(filepath.Join(opt.DataDir, "logs"), "main"), icons: newIcons(),
		projects: projects{busy: map[string]string{}, last: map[string]plugin.Text{}, note: map[string]plugin.Text{}, stop: map[string]func(){}, known: map[string]map[string]bool{}, soon: map[string]*Project{},
			opened: blender.Opened, leave: blender.Leave, installed: blender.Installed}}
	h.calls.off = func() bool { return st.IsOff(FeatureRecord) }
	if err := h.openPairing(); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(h.stagesDir()); err != nil { // left over from the last time
		h.Log.Print("cannot clean up: " + err.Error())
	}
	go h.tidyIcons()
	go func() { _, size := bin.Look(h.copies()); h.projects.copies.Store(size) }()
	os.RemoveAll(filepath.Join(opt.DataDir, "connect")) // may hold a token, see handOut
	return h, os.MkdirAll(opt.PluginsDir, 0o755)
}

func (h *Hub) Store() *Store      { return h.store }
func (h *Hub) PluginsDir() string { return h.opt.PluginsDir }

// Rescan reads the plugins folder again. A plugin that is running keeps
// running as it was until it is restarted.
func (h *Hub) Rescan() {
	found := plugin.Scan(h.opt.PluginsDir)
	h.mu.Lock()
	h.broken = []Broken{}
	seen := map[string]bool{}
	var gone []*runner
	for _, f := range found {
		if f.Err != nil {
			h.broken = append(h.broken, Broken{f.Folder, f.Err.Error()})
			continue
		}
		seen[f.Plugin.ID] = true
		r := h.runners[f.Plugin.ID]
		if r == nil {
			h.runners[f.Plugin.ID] = newRunner(h, f.Plugin)
			continue
		}
		r.mu.Lock()
		if r.cancel == nil {
			r.plug = f.Plugin
		}
		r.mu.Unlock()
	}
	for id, r := range h.runners {
		if !seen[id] {
			delete(h.runners, id)
			gone = append(gone, r)
		}
	}
	h.mu.Unlock()
	for _, r := range gone {
		r.stop()
	}
}

func (h *Hub) runner(id string) (*runner, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.runners[id]; r != nil {
		return r, nil
	}
	return nil, errors.New("no such plugin")
}

// NeedsApproval is returned by Start for a plugin whose files the user has not
// agreed to run yet, or whose files changed since.
type NeedsApproval struct{ Details }

// Details is what a plugin would run on this computer.
type Details struct {
	Digest  string            `json:"digest"`
	Changed bool              `json:"changed"`
	Folder  string            `json:"folder"`
	Command []string          `json:"command"`
	URL     string            `json:"url"`
	Env     map[string]string `json:"env"`
	Source  string            `json:"source"`
	License string            `json:"license"`
	Version string            `json:"version"`
	Free    []string          `json:"free"` // tools it wants to use without asking
	Auto    []string          `json:"auto"` // and those where fixed rules decide when to ask
	// Withdrawn says why the plugin was taken out of the market.
	Withdrawn plugin.Text `json:"withdrawn,omitempty"`
}

func (*NeedsApproval) Error() string { return "this plugin has not been approved yet" }

// Start runs a plugin. digest is what the user saw and agreed to, or empty.
func (h *Hub) Start(id, digest string) error {
	r, err := h.runner(id)
	if err != nil {
		return err
	}
	p, err := plugin.Load(r.dir()) // as it is now, not as it was at the last scan
	if err != nil {
		return err
	}
	if p.ID != id {
		return errors.New("the plugin's id changed, scan the folder again")
	}
	if !p.Supported(h.opt.Headless) {
		return errors.New("this plugin does not support this system")
	}
	c := h.store.Plugin(id)
	was := c.Approved
	if why := h.withdrawn(id); why != nil && c.Despite != why.key() {
		if digest != p.Digest {
			n := approval(p)
			n.Withdrawn = plugin.Text(why)
			return n
		}
		if err := h.store.Update(id, func(c *PluginConfig) { c.Despite = why.key() }); err != nil {
			return err
		}
	}
	if was != p.Digest {
		if digest != p.Digest {
			n := approval(p)
			n.Changed = was != ""
			return n
		}
		if err := h.store.Update(id, func(c *PluginConfig) { c.Approved = digest }); err != nil {
			return err
		}
	}
	// What runs now runs again the next time this program starts.
	if err := h.store.Update(id, func(c *PluginConfig) { c.Autostart = true }); err != nil {
		return err
	}
	r.start(p)
	return nil
}

// Stop stops a plugin until the user starts it again.
func (h *Hub) Stop(id string) error {
	r, err := h.runner(id)
	if err != nil {
		return err
	}
	r.stop()
	return h.store.Update(id, func(c *PluginConfig) { c.Autostart = false })
}

// Autostart starts what ran the last time, as long as its files are unchanged.
func (h *Hub) Autostart() {
	h.mu.Lock()
	var ids []string
	for id := range h.runners {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		if h.store.Plugin(id).Autostart || (h.opt.Headless && h.store.Plugin(id).Approved != "") {
			if err := h.Start(id, ""); err != nil {
				h.Log.Print(id + ": not started: " + err.Error())
			}
		}
	}
}

// Close stops everything.
func (h *Hub) Close() {
	h.mu.Lock()
	var rs []*runner
	for _, r := range h.runners {
		rs = append(rs, r)
	}
	h.mu.Unlock()
	var wg sync.WaitGroup
	for _, r := range rs {
		wg.Add(1)
		go func() { defer wg.Done(); r.stop() }()
	}
	wg.Wait()
	h.pair.helper.Close()
}

// Remove stops a plugin and moves its folder to plugins/.removed, from where
// it can be moved back. Its token and settings are deleted.
func (h *Hub) Remove(id string) error {
	r, err := h.runner(id)
	if err != nil {
		return err
	}
	if p := h.store.Plugin(id).Project; p != nil && h.opt.Fence != nil {
		if who, _ := h.opt.Fence.Port(p.Cage, h.port(id)); h.projectable(id) && who == cage.Inside {
			return problem("项目文件夹里的 Blender 还开着。先存好、关掉它。", "The Blender in the project folder is still open. Save and close it first.")
		}
		r.stop()
		if err := h.letGo(id, p); err != nil {
			return err
		}
		if err := h.afterwards(id, p); err != nil {
			h.Log.Print(id + ": project folder: " + err.Error())
		}
	}
	r.stop()
	if _, err := h.putAway(r.dir()); err != nil {
		return err
	}
	err = h.store.Forget(id)
	h.Rescan()
	return err
}

// SetSettings stores values from the interface. Unknown keys are refused.
func (h *Hub) SetSettings(id string, values map[string]string) error {
	r, err := h.runner(id)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defs := r.plug.Settings
	r.mu.Unlock()
	for k, v := range values {
		i := slices.IndexFunc(defs, func(s plugin.Setting) bool { return s.Key == k })
		if i < 0 {
			return fmt.Errorf("no setting %q", k)
		}
		if err := h.store.SetSetting(id, k, strings.TrimSpace(v), defs[i].Secret); err != nil {
			return err
		}
	}
	return nil
}

func (h *Hub) Logs(id string) ([]string, error) {
	if id == "main" {
		return h.Log.Lines(), nil
	}
	r, err := h.runner(id)
	if err != nil {
		return nil, err
	}
	return r.log.Lines(), nil
}

// SettingView is a setting without its value when it is a secret.
type SettingView struct {
	plugin.Setting
	Value string `json:"value"`
	Set   bool   `json:"set"`
}

type CheckView struct {
	Name plugin.Text `json:"name"`
	Hint plugin.Text `json:"hint,omitempty"`
	Port string      `json:"port"`
	OK   bool        `json:"ok"`
}

type NeedView struct {
	Command string `json:"command"`
	Install string `json:"install"`
}

type View struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Description plugin.Text   `json:"description"`
	Homepage    string        `json:"homepage"`
	License     string        `json:"license"`
	Shelf       string        `json:"shelf"` // one of market.Kinds
	Icon        string        `json:"icon"`  // see icons.go
	Transport   string        `json:"transport"`
	Supported   bool          `json:"supported"`
	State       State         `json:"state"`
	Detail      string        `json:"detail"`
	Arg         string        `json:"arg"`
	Since       int64         `json:"since"`
	External    bool          `json:"external"` // running, but not started by us, so not ours to stop
	ConnectOnly bool          `json:"connectOnly"`
	Autostart   bool          `json:"autostart"`
	Approved    bool          `json:"approved"`
	Root        bool          `json:"root"`
	Tools       []ToolView    `json:"tools"`
	Other       plugin.Level  `json:"other"` // for tools that nobody says anything about
	Settings    []SettingView `json:"settings"`
	Checks      []CheckView   `json:"checks"`
	Missing     []NeedView    `json:"missing"`
	Source      *Source       `json:"source,omitempty"`
	Update      *Newer        `json:"update,omitempty"` // at its Git address
	Last        *Entry        `json:"last,omitempty"`   // the latest call
	Connections []ConnView    `json:"connections"`
	Project     *ProjectView  `json:"project,omitempty"`   // for plugins that can have one
	Why         plugin.Text   `json:"why,omitempty"`       // what a failure means, as far as it can be told
	Withdrawn   plugin.Text   `json:"withdrawn,omitempty"` // why the market no longer has it
}

// ToolView is a tool with its level. Set is the user's own choice, Suggested
// what the plugin says.
type ToolView struct {
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Level       plugin.Level `json:"level"`
	Set         plugin.Level `json:"set,omitempty"`
	Suggested   plugin.Level `json:"suggested"`
	Only        []string     `json:"only,omitempty"`  // asks when there are other arguments
	Known       []Known      `json:"known,omitempty"` // what the user allowed for good
}

// ConnView is one way in: the plugin's own token, which has no ID, or the
// token of one AI.
type ConnView struct {
	Connection
	All   bool   `json:"all,omitempty"`   // an AI that is connected to every plugin
	Used  int64  `json:"used,omitempty"`  // unix time in ms, since this program started
	Agent string `json:"agent,omitempty"` // what it calls itself; anyone can write anything there
}

// tools lists what the server offers, or what the last one did, together with
// the names that only the settings mention.
func (h *Hub) tools(r *runner, p *plugin.Plugin, c PluginConfig, list []bridge.Tool, extra []string) []ToolView {
	list = slices.Clone(list)
	have := func(name string) bool {
		return slices.ContainsFunc(list, func(t bridge.Tool) bool { return t.Name == name })
	}
	names := slices.Clone(extra)
	if len(list) == 0 {
		for _, r := range p.Access {
			names = append(names, r.Tools...)
		}
	}
	for n := range c.Access {
		names = append(names, n)
	}
	for n := range c.Always {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if !have(n) && !strings.ContainsAny(n, "*?[") {
			list = append(list, bridge.Tool{Name: n})
		}
	}
	out := make([]ToolView, 0, len(list))
	for _, t := range list {
		ru := rule(p, c, t.Name)
		bare := c
		bare.Access = map[string]plugin.Level{otherTools: c.Access[otherTools]}
		without := rule(p, bare, t.Name)
		v := ToolView{Name: t.Name, Description: t.Description, Level: ru.Level, Set: c.Access[t.Name], Suggested: without.Level, Only: without.Only}
		for _, k := range c.Always[t.Name] {
			v.Known = append(v.Known, Known{k, label(k)})
		}
		out = append(out, v)
	}
	return out
}

type StateView struct {
	Name       string   `json:"name"`
	Version    string   `json:"version"`
	Plugins    []View   `json:"plugins"`
	Broken     []Broken `json:"broken"`
	MCPAddr    string   `json:"mcpAddr"`
	MCPError   string   `json:"mcpError"`
	PublicBase string   `json:"publicBase"`
	Denied     int64    `json:"denied"`
	PluginsDir string   `json:"pluginsDir"`
	DataDir    string   `json:"dataDir"`
	Asks       []*Ask   `json:"asks"`
	Builtin    []Choice `json:"builtin"` // that come with the program and are not in place

	Network dial.Settings `json:"network"`
	Off     []string      `json:"off"`               // features that the user switched off
	Looked  int64         `json:"looked,omitempty"`  // when the plugins were last checked for updates
	Looking bool          `json:"looking,omitempty"` // right now
	Welcome bool          `json:"welcome,omitempty"` // nobody has used it on this computer yet
	Copies  int64         `json:"copies,omitempty"`  // bytes that an older version left, see ClearCopies
}

func (h *Hub) View() StateView {
	base, root := h.store.Global()
	ais := h.store.AIs()
	last := h.calls.last()
	h.mu.Lock()
	out := StateView{Name: brand.Name, Version: h.opt.Version, Plugins: []View{}, Broken: slices.Clone(h.broken), MCPAddr: h.mcpAddr, MCPError: h.mcpErr,
		PublicBase: base, Denied: h.denied.Load(), PluginsDir: h.opt.PluginsDir, DataDir: h.opt.DataDir, Asks: h.Asks(), Copies: h.projects.copies.Load()}
	var rs []*runner
	for _, r := range h.runners {
		rs = append(rs, r)
	}
	h.mu.Unlock()
	for _, r := range rs {
		r.mu.Lock()
		p := r.plug
		v := View{ID: p.ID, Name: p.Name, Version: p.Version, Description: p.Description, Homepage: p.Homepage, License: p.License, Shelf: market.Kind(&p.Manifest),
			Transport: p.Transport, Supported: p.Supported(h.opt.Headless), State: r.state, Detail: r.detail, Arg: r.arg,
			Since: r.since.Unix(), External: r.state == Running && !r.own, ConnectOnly: p.Run == nil, Root: p.ID == root}
		list, extra := r.tools, r.extra
		r.mu.Unlock()
		c := h.store.Plugin(p.ID)
		v.Autostart, v.Approved = c.Autostart, c.Approved == p.Digest
		v.Tools, v.Other = h.tools(r, p, c, list, extra), rule(p, PluginConfig{Access: map[string]plugin.Level{otherTools: c.Access[otherTools]}}, "").Level
		var keys []string
		for _, s := range p.Settings {
			keys = append(keys, s.Key)
		}
		got, _ := h.store.Settings(p.ID, keys)
		vars := plugin.Vars{Dir: p.Dir, Settings: got, Defaults: map[string]string{}}
		for _, s := range p.Settings {
			vars.Defaults[s.Key] = s.Default
			sv := SettingView{Setting: s, Set: got[s.Key] != ""}
			if !s.Secret {
				sv.Value = got[s.Key]
			}
			v.Settings = append(v.Settings, sv)
		}
		for _, c := range p.Checks {
			port, err := vars.Expand(c.Port)
			v.Checks = append(v.Checks, CheckView{c.Name, c.Hint, port, err == nil && Listening("127.0.0.1:"+port)})
		}
		v.Missing = missing(p)
		for _, x := range append([]Connection{{}}, c.Connections...) {
			at, agent := h.used.of(p.ID, x.ID)
			v.Connections = append(v.Connections, ConnView{x, false, at, agent})
		}
		for _, x := range ais {
			at, agent := h.used.of(p.ID, x.ID)
			v.Connections = append(v.Connections, ConnView{x.on(c), true, at, agent})
		}
		v.Source, v.Last, v.Update = c.Source, last[p.ID], h.updates.of(p.ID, p.Digest)
		if v.Source == nil && h.builtin(p.ID) {
			v.Source = &Source{Kind: "builtin"}
		}
		v.Icon = h.pluginLook(p, c.Source)
		v.Project = h.projectView(p.ID)
		v.Withdrawn = plugin.Text(h.withdrawn(p.ID))
		if (v.State == Failed || v.State == Retrying) && v.Detail == "error" {
			v.Why = explain(v.Arg, r.log.Lines())
		}
		out.Plugins = append(out.Plugins, v)
	}
	out.Builtin, out.Network, out.Off = h.Builtin(), h.store.Network(), h.store.off()
	out.Looked, out.Looking = h.updates.when()
	out.Welcome = h.store.Welcome()
	slices.SortFunc(out.Plugins, func(a, b View) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// SetMCP records how the MCP port is doing.
func (h *Hub) SetMCP(addr, problem string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mcpAddr, h.mcpErr = addr, problem
}

// MCP is what the tunnel may reach: /<plugin>/mcp, and /mcp for one plugin the
// user picked. Every request needs that plugin's token. For the AIs that are
// connected on this computer /mcp is every plugin; their tokens do not work
// through a tunnel.
func (h *Hub) MCP() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if ai, ok := h.ai(r); ok {
			h.serveAll(w, r, ai)
			return
		}
		_, root := h.store.Global()
		h.serve(w, r, root)
	})
	mux.HandleFunc("/{id}/mcp", func(w http.ResponseWriter, r *http.Request) { h.serve(w, r, r.PathValue("id")) })
	return mux
}

func (h *Hub) serve(w http.ResponseWriter, r *http.Request, id string) {
	run, err := h.runner(id)
	kind, got, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	var from Connection
	ok := false
	if err == nil {
		from, ok = h.store.Who(id, strings.TrimSpace(got))
	}
	if !ok || !strings.EqualFold(kind, "Bearer") {
		// The same answer whether the token is wrong or there is no such plugin.
		h.denied.Add(1)
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "unauthorized\n")
		return
	}
	h.endpoint(run, from, r).ServeHTTP(w, r)
}

// endpoint serves one plugin to one caller, for one request.
func (h *Hub) endpoint(run *runner, from Connection, r *http.Request) *bridge.Endpoint {
	h.used.now(run.id(), from.ID, r.Header)
	return &bridge.Endpoint{
		Note:    h.note(run, from),
		Backend: func(quick bool) (bridge.Backend, error) { return run.get(r.Context(), quick) },
		Visible: func(tool string) bool { return h.visible(run, tool) },
		Asks:    func(tool string) bool { return h.mayAsk(run, tool) },
		Hint:    func(tool string) bridge.Hint { return h.hint(run, tool) },
		Gate:    func(ctx context.Context, c bridge.Call) (func(string), string) { return h.gate(ctx, run, from, c) },
		Log: func(what string, took time.Duration, problem string) {
			line := "→ " + what
			if from.Name != "" {
				line += "  (" + from.Name + ")"
			}
			if took > 0 {
				line += fmt.Sprintf("  %.1fs", took.Seconds())
			}
			if problem != "" {
				line += "  ✗ " + problem
			}
			run.log.Print(line)
		},
		StreamAfter: 10 * time.Second,
		KeepAlive:   15 * time.Second,
	}
}

// Test asks a running plugin for its tools, the way a client would.
func (h *Hub) Test(ctx context.Context, id string) (int, error) {
	r, err := h.runner(id)
	if err != nil {
		return 0, err
	}
	b, err := r.get(ctx, true)
	if err != nil {
		return 0, err
	}
	t, err := bridge.ListTools(ctx, b)
	return len(t), err
}

func (h *Hub) Has(id string) bool { _, err := h.runner(id); return err == nil }
