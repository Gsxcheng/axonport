package hub

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/bridge"
	"hub.local/internal/clients"
	"hub.local/internal/plugin"
)

// AI is an AI program on this computer that was connected once and sees every
// plugin that is on, also those that come later.
type AI struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Client string `json:"client,omitempty"` // one of clients.Programs, or the user pasted it in somewhere
	Met    bool   `json:"met,omitempty"`    // it has called a tool
}

// everyone stands in place of a plugin where tokens and visits are kept.
const everyone = "*"

func (a AI) on(c PluginConfig) Connection {
	return Connection{ID: a.ID, Name: a.Name, Handed: slices.Contains(c.Handed, a.ID)}
}

func (s *Store) AIs() []AI {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.cfg.AIs)
}

func (s *Store) whoAll(token string) (AI, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	got := sha256.Sum256([]byte(token))
	for _, a := range s.cfg.AIs {
		t, err := unseal(s.sec.Tokens[connKey(everyone, a.ID)])
		if want := sha256.Sum256([]byte(t)); err == nil && t != "" && subtle.ConstantTimeCompare(got[:], want[:]) == 1 {
			return a, true
		}
	}
	return AI{}, false
}

func (s *Store) newAI(name, client string) (AI, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cfg.AIs) >= maxConnections {
		return AI{}, "", plugin.NewProblem("太多了，先断开几个不用的", "There are too many, disconnect some first")
	}
	a := AI{ID: newID(), Name: name, Client: client}
	t, err := s.newToken(connKey(everyone, a.ID), "")
	if err != nil {
		return AI{}, "", err
	}
	s.cfg.AIs = append(slices.Clone(s.cfg.AIs), a)
	return a, t, s.save()
}

func (s *Store) dropAI(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.AIs = slices.DeleteFunc(slices.Clone(s.cfg.AIs), func(a AI) bool { return a.ID == id })
	for _, p := range s.cfg.Plugins {
		p.Handed = slices.DeleteFunc(slices.Clone(p.Handed), func(x string) bool { return x == id })
	}
	delete(s.sec.Tokens, connKey(everyone, id))
	return errors.Join(s.save(), s.saveSecrets())
}

func (s *Store) met(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.cfg.AIs {
		if a.ID == id && !a.Met {
			s.cfg.AIs = slices.Clone(s.cfg.AIs)
			s.cfg.AIs[i].Met = true
			s.save()
		}
	}
}

// Welcome says that this computer sees the program for the first time: no AI
// is connected and nothing was ever started.
func (s *Store) Welcome() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Welcomed || len(s.cfg.AIs) > 0 {
		return false
	}
	for _, p := range s.cfg.Plugins {
		if p.Approved != "" {
			return false
		}
	}
	return true
}

func (s *Store) Welcomed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Welcomed = true
	return s.save()
}

/* ---- serving ---- */

// ai finds the AI that a request comes from. Its token opens every plugin, so
// it is good only on this computer and never through a tunnel.
func (h *Hub) ai(r *http.Request) (AI, bool) {
	kind, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(kind, "Bearer") {
		return AI{}, false
	}
	for _, n := range []string{"Cf-Ray", "Cf-Connecting-Ip", "X-Forwarded-For", "X-Forwarded-Host", "Forwarded"} {
		if r.Header.Get(n) != "" {
			return AI{}, false
		}
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		return AI{}, false
	}
	return h.store.whoAll(strings.TrimSpace(token))
}

const (
	listWait  = 6 * time.Second // for plugins that start together with an AI; some give up after 10
	maxName   = 48              // clients put the name of the server in front, and some stop at 64
	ownTool   = brand.ID + "_plugins"
	ownAbout  = "Lists the " + brand.Name + " plugins on the user's computer: which are on and which are off. With the id of a plugin it gives that plugin's own instructions, so read them before you use its tools for the first time."
	ownSchema = `{"type":"object","properties":{"plugin":{"type":"string","description":"The id of one plugin, to read its instructions"}}}`
)

// wire is the name of a tool where all plugins are together.
func wire(id, tool string) string {
	n := id + "__" + tool
	if len(n) <= maxName {
		return n
	}
	sum := sha256.Sum256([]byte(n))
	return n[:maxName-7] + "_" + hex.EncodeToString(sum[:3])
}

// all lists the plugins in the order of their ids, which stays the same.
func (h *Hub) all() []*runner {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make([]string, 0, len(h.runners))
	for id := range h.runners {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]*runner, 0, len(ids))
	for _, id := range ids {
		out = append(out, h.runners[id])
	}
	return out
}

func (r *runner) is() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

func (h *Hub) serveAll(w http.ResponseWriter, r *http.Request, ai AI) {
	h.used.now(everyone, ai.ID, r.Header)
	at := func(run *runner) *bridge.Endpoint {
		return h.endpoint(run, ai.on(h.store.Plugin(run.id())), r)
	}
	m := bridge.Many{
		Version: h.opt.Version,
		Note: "Each tool belongs to a plugin on the user's computer, named in front of the two underscores. " + h.nowOn() +
			" Call " + ownTool + " with a plugin's id before you use its tools for the first time: it gives the plugin's own instructions.",
		Tools: func(ctx context.Context) []json.RawMessage { return h.allTools(ctx, at) },
		Find: func(tool string) (*bridge.Endpoint, string) {
			h.called(ai)
			for _, run := range h.all() {
				id := run.id()
				run.mu.Lock()
				tools := run.tools
				run.mu.Unlock()
				for _, t := range tools {
					if wire(id, t.Name) == tool {
						return at(run), t.Name
					}
				}
				if name, ok := strings.CutPrefix(tool, id+"__"); ok && len(tools) == 0 {
					return at(run), name // it has not listed them yet, and says better what is wrong
				}
			}
			return nil, ""
		},
		Own: func(tool string, args json.RawMessage) (string, bool) {
			if tool != ownTool {
				return "", false
			}
			h.called(ai)
			var a struct{ Plugin string }
			json.Unmarshal(args, &a)
			return h.tell(a.Plugin, at), true
		},
		Changed:   h.other.Wait,
		KeepAlive: 15 * time.Second,
	}
	m.ServeHTTP(w, r)
}

func (h *Hub) called(ai AI) {
	h.used.now(everyone+"called", ai.ID, http.Header{})
	if !ai.Met {
		h.store.met(ai.ID)
	}
}

func (h *Hub) nowOn() string {
	var on []string
	for _, r := range h.all() {
		if r.is() == Running {
			on = append(on, r.id())
		}
	}
	if len(on) == 0 {
		return "No plugin is on right now; the user switches them on in " + brand.Name + "."
	}
	return "On right now: " + strings.Join(on, ", ") + "."
}

func (h *Hub) allTools(ctx context.Context, at func(*runner) *bridge.Endpoint) []json.RawMessage {
	rs := h.all()
	for end := time.Now().Add(listWait); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(50 * time.Millisecond) {
		if !slices.ContainsFunc(rs, func(r *runner) bool { return r.is() == Starting }) {
			break
		}
	}
	lists := make([][]json.RawMessage, len(rs))
	var wg sync.WaitGroup
	for i, r := range rs {
		if r.is() != Running {
			continue
		}
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, listWait)
			defer cancel()
			id := r.id()
			tools, err := at(r).Tools(ctx)
			if err != nil {
				r.log.Print("→ tools/list  ✗ " + err.Error())
				return
			}
			for _, t := range tools {
				var m map[string]json.RawMessage
				var name string
				if json.Unmarshal(t, &m) != nil || json.Unmarshal(m["name"], &name) != nil {
					continue
				}
				m["name"], _ = json.Marshal(wire(id, name))
				// Some clients turn away the whole list for one tool that lacks this,
				// and here that would take every other plugin with it.
				if s := m["inputSchema"]; len(s) == 0 || s[0] != '{' {
					m["inputSchema"] = json.RawMessage(`{"type":"object"}`)
				}
				if b, err := bridge.Encode(m); err == nil {
					lists[i] = append(lists[i], b)
				}
			}
		})
	}
	wg.Wait()
	own, _ := bridge.Encode(map[string]any{"name": ownTool, "title": brand.Name, "description": ownAbout,
		"inputSchema": json.RawMessage(ownSchema), "annotations": map[string]bool{"readOnlyHint": true, "openWorldHint": false}})
	return slices.Concat([]json.RawMessage{own}, slices.Concat(lists...))
}

// tell answers the one tool that is our own.
func (h *Hub) tell(id string, at func(*runner) *bridge.Endpoint) string {
	var out []string
	for _, r := range h.all() {
		r.mu.Lock()
		p, state, arg := r.plug, r.state, r.arg
		r.mu.Unlock()
		line := "- " + p.ID + " (" + p.Name + "): "
		switch state {
		case Running:
			line += "on, its tools start with " + p.ID + "__"
		case Starting, Retrying:
			line += "starting"
		case Waiting:
			line += "on, but it waits for a program that is not open: " + arg
		case Failed:
			line += "it did not start; the user sees why in " + brand.Name
		default:
			line += "off"
		}
		if d := p.Description["en"]; d != "" {
			line += ". " + d
		}
		if id != p.ID {
			out = append(out, line)
			continue
		}
		words := ""
		if state == Running {
			words = at(r).Words()
		}
		if words == "" {
			words = "It gives no instructions of its own."
		}
		return line + "\n\n" + words
	}
	if id != "" {
		return "There is no plugin with the id " + id + ". These are there:\n" + strings.Join(out, "\n")
	}
	if len(out) == 0 {
		return "No plugin is installed yet. The user installs them on the page of " + brand.Name + "."
	}
	return strings.Join(out, "\n") + "\n\nOnly the user can switch plugins on and off, on the page of " + brand.Name + " on their computer."
}

/* ---- connecting ---- */

// places remembers what the settings files of the programs said, because the
// page asks often and some of them are large.
type places struct {
	mu   sync.Mutex
	at   *clients.Place // changed only by tests
	seen map[string]placeSeen
}

type placeSeen struct {
	mod  time.Time
	size int64
	text string
	err  error
}

func (h *Hub) place() clients.Place {
	h.places.mu.Lock()
	defer h.places.mu.Unlock()
	if h.places.at == nil {
		p := clients.Here()
		h.places.at = &p
	}
	return *h.places.at
}

func (h *Hub) entry(p *clients.Program) (string, error) {
	at := h.place()
	info, err := os.Stat(p.File(at))
	if p.File(at) == "" || err != nil {
		return "", nil
	}
	h.places.mu.Lock()
	defer h.places.mu.Unlock()
	if s, ok := h.places.seen[p.ID]; ok && s.mod.Equal(info.ModTime()) && s.size == info.Size() {
		return s.text, s.err
	}
	text, err := p.Now(at)
	if h.places.seen == nil {
		h.places.seen = map[string]placeSeen{}
	}
	h.places.seen[p.ID] = placeSeen{info.ModTime(), info.Size(), text, err}
	return text, err
}

// AIView is an AI program for the page, connected or not.
type AIView struct {
	ID     string `json:"id"` // of the program, or of the connection when we do not know the program
	Name   string `json:"name"`
	Icon   string `json:"icon,omitempty"` // see icons.go
	Known  bool   `json:"known"`          // one of clients.Programs
	Bundle bool   `json:"bundle"`         // it asks its user itself
	Paste  bool   `json:"paste"`          // its user pastes it in
	Found  bool   `json:"found"`
	On     bool   `json:"on"`
	Lost   bool   `json:"lost,omitempty"` // it was connected, and its settings no longer say so
	Used   int64  `json:"used,omitempty"` // unix time in ms, since this program started
	Called int64  `json:"called,omitempty"`
	Met    bool   `json:"met,omitempty"`
}

func (h *Hub) address() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return "http://" + h.mcpAddr + "/mcp"
}

func (h *Hub) AIs() []AIView {
	at, list := h.place(), h.store.AIs()
	url := h.address()
	fill := func(v AIView, a AI) AIView {
		v.Used, _ = h.used.of(everyone, a.ID)
		v.Called, _ = h.used.of(everyone+"called", a.ID)
		v.On, v.Met = true, a.Met
		return v
	}
	out := []AIView{}
	for i := range clients.Programs {
		p := &clients.Programs[i]
		v := AIView{ID: p.ID, Name: p.Name, Icon: "ai:" + p.ID, Known: true, Bundle: p.Bundle, Paste: p.Paste, Found: p.Found(at)}
		if j := slices.IndexFunc(list, func(a AI) bool { return a.Client == p.ID }); j >= 0 {
			v = fill(v, list[j])
			v.Found = true
			if !p.Bundle && !p.Paste {
				token, _ := h.store.ConnToken(everyone, list[j].ID)
				if now, err := h.entry(p); err == nil && !(strings.Contains(now, token) && strings.Contains(now, `"`+url+`"`)) {
					v.On, v.Lost = false, true
				}
			}
		}
		out = append(out, v)
	}
	for _, a := range list {
		if a.Client == "" {
			out = append(out, fill(AIView{ID: a.ID, Name: a.Name, Found: true}, a))
		}
	}
	return out
}

// Plan is what connecting a program would change, for the user to look at.
type Plan struct {
	File     string `json:"file"`
	Text     string `json:"text"`
	Replaces string `json:"replaces,omitempty"` // an entry of the same name that somebody else wrote
}

var errNoClient = errors.New("no such program")

func (h *Hub) PlanAI(id string) (*Plan, error) {
	p := clients.Find(id)
	if p == nil {
		return nil, errNoClient
	}
	if p.Bundle || p.Paste {
		return &Plan{}, nil
	}
	now, err := h.entry(p)
	if err != nil {
		return nil, err
	}
	v := &Plan{File: p.File(h.place()), Text: clients.Mask(p.Entry(h.address(), "x"))}
	for _, a := range h.store.AIs() {
		if t, _ := h.store.ConnToken(everyone, a.ID); a.Client == id && t != "" && strings.Contains(now, t) {
			now = "" // our own
		}
	}
	v.Replaces = clients.Mask(now)
	return v, nil
}

// ConnectAI connects a program. For one that asks its user itself it gives the
// file that the program has to open.
func (h *Hub) ConnectAI(id string) (open string, err error) {
	p := clients.Find(id)
	if p == nil {
		return "", errNoClient
	}
	var old []AI
	for _, a := range h.store.AIs() {
		if a.Client == id {
			old = append(old, a)
		}
	}
	a, token, err := h.store.newAI(p.Name, id)
	if err != nil {
		return "", err
	}
	if p.Bundle {
		var b []byte
		if b, err = clients.Bundle(h.address(), token); err == nil {
			open, err = h.handOut(b)
		}
	} else if !p.Paste {
		err = p.Connect(h.place(), h.address(), token, h.backup(p))
	}
	if err != nil {
		h.store.dropAI(a.ID)
		return "", err
	}
	for _, o := range old {
		h.store.dropAI(o.ID)
	}
	h.Log.Print("connected: " + p.Name)
	return open, nil
}

func (h *Hub) backup(p *clients.Program) string {
	return filepath.Join(h.opt.DataDir, "backups", p.ID+"-"+strings.TrimPrefix(filepath.Base(p.File(h.place())), "."))
}

// handOut puts the bundle where the other program can read it, for as long as
// it takes to install it: there is a token inside.
func (h *Hub) handOut(b []byte) (string, error) {
	dir := filepath.Join(h.opt.DataDir, "connect")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, brand.Name+".mcpb")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return "", err
	}
	time.AfterFunc(15*time.Minute, func() { os.RemoveAll(dir) })
	return path, nil
}

// NewAI makes a connection for a program that we do not know, and gives what
// its user has to paste in.
func (h *Hub) NewAI(name string) (id, text string, err error) {
	if name = first(plain(name), maxConnName); name == "" {
		return "", "", plugin.NewProblem("先起个名字", "It needs a name")
	}
	if slices.ContainsFunc(h.store.AIs(), func(a AI) bool { return strings.EqualFold(a.Name, name) }) {
		return "", "", plugin.NewProblem("已经有一个叫这个名字的", "There is one of this name already")
	}
	a, token, err := h.store.newAI(name, "")
	if err != nil {
		return "", "", err
	}
	return a.ID, clients.Common(h.address(), token), nil
}

// PasteAI gives the text for a program that its user has to paste it into. id
// is that of the program or of the connection.
func (h *Hub) PasteAI(id string) (string, error) {
	text := clients.Common
	if p := clients.Find(id); p != nil {
		if !p.Paste {
			return "", errNoClient
		}
		text = p.Entry
		if i := slices.IndexFunc(h.store.AIs(), func(a AI) bool { return a.Client == id }); i >= 0 {
			id = h.store.AIs()[i].ID
		}
	}
	token, err := h.store.ConnToken(everyone, id)
	if err != nil {
		return "", err
	}
	return text(h.address(), token), nil
}

// DisconnectAI ends a connection: the token stops working at once, and the
// entry goes out of the program's settings.
func (h *Hub) DisconnectAI(id string) error {
	i := slices.IndexFunc(h.store.AIs(), func(a AI) bool { return a.ID == id || (a.Client != "" && a.Client == id) })
	if i < 0 {
		return errors.New("no such connection")
	}
	a := h.store.AIs()[i]
	token, _ := h.store.ConnToken(everyone, a.ID)
	if err := h.store.dropAI(a.ID); err != nil {
		return err
	}
	h.Log.Print("disconnected: " + a.Name)
	if p := clients.Find(a.Client); p != nil && !p.Bundle && !p.Paste {
		if err := p.Disconnect(h.place(), token, h.backup(p)); err != nil {
			h.Log.Print(a.Name + ": " + err.Error())
			return plugin.NewProblem("已经断开，它连不上了。只是它设置文件里那一段没能删掉，可以自己删。",
				"It is disconnected and cannot connect any more. Only the entry in its settings file could not be removed; you can delete it yourself.")
		}
	}
	return nil
}
