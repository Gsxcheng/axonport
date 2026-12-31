package hub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/bridge"
	"hub.local/internal/cage"
	"hub.local/internal/plugin"
	"hub.local/internal/review"
)

const (
	askTimeout   = 2 * time.Minute
	quickTimeout = 80 * time.Second // proxies drop a silent request after about 100 s
	maxAsks      = 4                // per plugin; more would only teach people to click yes
	maxShown     = 256 << 10        // longer arguments cannot be read, so they are refused
	otherTools   = "*"
)

// Answers to an Ask.
const (
	Once   = "once"   // this call
	Always = "always" // this call, and from now on whatever else it holds of the same kinds
	Deny   = "deny"
)

// Ask is a call that waits for the user.
type Ask struct {
	ID     string      `json:"id"`
	Plugin string      `json:"plugin"`
	Name   string      `json:"name"` // of the plugin
	Tool   string      `json:"tool"`
	From   string      `json:"from,omitempty"` // the connection, unless it is the plugin's own token
	Note   plugin.Text `json:"note,omitempty"`
	Text   string      `json:"text"`  // every argument, readable
	Until  int64       `json:"until"` // unix time in ms
	// Why says what in the call needs a yes, and Always what a yes for good
	// covers. It is empty when only this one call can be allowed.
	Why    []plugin.Text `json:"why,omitempty"`
	Always []plugin.Text `json:"always,omitempty"`

	// The same for someone who does not read code. All of it comes from the
	// rules, except for Reason.
	Level  review.Level  `json:"level"`
	Unsure bool          `json:"unsure"`         // the rules cannot tell what it does
	Tooled bool          `json:"tooled"`         // it is a listed tool, so Note says what it does
	Do     []plugin.Text `json:"do"`             // what it does
	Files  plugin.Text   `json:"files"`          // what becomes of the user's files
	Net    plugin.Text   `json:"net"`            // whether it goes online
	Care   []plugin.Text `json:"care,omitempty"` // what else is worth knowing
	Often  []plugin.Text `json:"often,omitempty"`
	Reason string        `json:"reason,omitempty"` // what the AI says it is for; nobody checked it
	Tip    plugin.Text   `json:"tip,omitempty"`    // how to be asked less

	kinds  []string
	answer chan string
	gone   chan struct{}
}

// Gone closes when the call no longer waits.
func (a *Ask) Gone() <-chan struct{} { return a.gone }

type asks struct {
	mu     sync.Mutex
	open   []*Ask
	notify func(*Ask)
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// OnAsk sets what brings a question to the user. It must not block.
func (h *Hub) OnAsk(f func(*Ask)) {
	h.asks.mu.Lock()
	defer h.asks.mu.Unlock()
	h.asks.notify = f
}

// Asks lists what waits for an answer now.
func (h *Hub) Asks() []*Ask {
	h.asks.mu.Lock()
	defer h.asks.mu.Unlock()
	return append([]*Ask{}, h.asks.open...)
}

// Answer settles one question. The first answer counts.
func (h *Hub) Answer(id, answer string) error {
	if answer != Once && answer != Always && answer != Deny {
		return errors.New("no such answer")
	}
	s := &h.asks
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.open, func(a *Ask) bool { return a.ID == id })
	if i < 0 {
		return errors.New("this call no longer waits")
	}
	a := s.open[i]
	if answer == Always {
		if len(a.kinds) == 0 {
			return errors.New("this one can only be allowed once")
		}
		if err := h.remember(a.Plugin, a.Tool, a.kinds); err != nil {
			return err
		}
		known := h.store.Plugin(a.Plugin).Always[a.Tool]
		for _, o := range slices.Clone(s.open) {
			if o != a && o.Plugin == a.Plugin && o.Tool == a.Tool && len(o.kinds) > 0 && covered(o.kinds, known) {
				s.settle(o, Always)
			}
		}
	}
	s.settle(a, answer)
	return nil
}

func (s *asks) settle(a *Ask, answer string) { // with mu held
	if i := slices.Index(s.open, a); i >= 0 {
		s.open = slices.Delete(s.open, i, i+1)
		a.answer <- answer // has room for one
		close(a.gone)
	}
}

// drop turns down what waits for a plugin, or for one of its tools.
func (h *Hub) drop(id, tool string) {
	s := &h.asks
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range slices.Clone(s.open) {
		if a.Plugin == id && (tool == "" || a.Tool == tool) {
			s.settle(a, Deny)
		}
	}
}

// SetAccess stores the user's level for a tool; an empty one goes back to what
// the plugin suggests. Only the page on this computer reaches this.
func (h *Hub) SetAccess(id, tool string, level plugin.Level) error {
	if !h.Has(id) {
		return errors.New("no such plugin")
	}
	if tool == "" || (level != "" && !level.Valid()) {
		return errors.New("no such level")
	}
	err := h.store.Update(id, func(c *PluginConfig) {
		next := map[string]plugin.Level{} // Plugin hands out the old map, so replace it
		for k, v := range c.Access {
			next[k] = v
		}
		delete(next, tool)
		if level != "" {
			next[tool] = level
		}
		c.Access = next
		if level == plugin.Off || level == plugin.Ask { // stricter, so what was allowed before goes too
			c.Always = without(c.Always, tool, "")
		}
	})
	h.other.Fire()
	if level == plugin.Off || level == plugin.Ask {
		if tool == otherTools {
			tool = ""
		}
		h.drop(id, tool)
	}
	return err
}

// rule joins what the user and the plugin say about a tool.
func rule(p *plugin.Plugin, c PluginConfig, tool string) plugin.Rule {
	r := p.Rule(tool)
	if l := c.Access[tool]; l.Valid() {
		return plugin.Rule{Tools: []string{tool}, Level: l, Note: r.Note, Code: r.Code, Claims: r.Claims}
	}
	if l := c.Access[otherTools]; l.Valid() && len(r.Tools) == 0 {
		r.Level = l
	}
	return r
}

// asked says whether it was the user who wants to be asked about a tool.
func (h *Hub) asked(p *plugin.Plugin, tool string) bool {
	c := h.store.Plugin(p.ID)
	if l := c.Access[tool]; l.Valid() {
		return l == plugin.Ask
	}
	return c.Access[otherTools] == plugin.Ask && len(p.Rule(tool).Tools) == 0
}

func (h *Hub) visible(r *runner, tool string) bool {
	r.mu.Lock()
	p := r.plug
	r.mu.Unlock()
	return p.ToolAllowed(tool) && rule(p, h.store.Plugin(p.ID), tool).Level != plugin.Off
}

func (h *Hub) mayAsk(r *runner, tool string) bool {
	r.mu.Lock()
	p := r.plug
	r.mu.Unlock()
	ru := rule(p, h.store.Plugin(p.ID), tool)
	return ru.Level != plugin.Allow || len(ru.Only) > 0
}

// hint says what is known about a tool, for callers that go by it.
func (h *Hub) hint(r *runner, tool string) bridge.Hint {
	r.mu.Lock()
	p := r.plug
	r.mu.Unlock()
	switch {
	case p.Rule(tool).Code != "":
		return bridge.RunsCode
	case h.store.Plugin(p.ID).Source == nil && h.builtin(p.ID) && slices.Contains(h.opt.Reads[p.ID], tool):
		return bridge.OnlyReads
	}
	return bridge.NoHint
}

// gate decides about one call and writes it down. Nothing that comes in
// through the MCP port can change what it goes by.
func (h *Hub) gate(ctx context.Context, r *runner, from Connection, c bridge.Call) (func(string), string) {
	r.mu.Lock()
	p := r.plug
	r.mu.Unlock()
	ru := rule(p, h.store.Plugin(p.ID), c.Name)
	names := make([]string, 0, len(c.Args))
	for k := range c.Args {
		names = append(names, k)
	}
	level := ru.For(names)
	if !p.ToolAllowed(c.Name) && c.Name != bridge.ReadResource && c.Name != bridge.GetPrompt {
		level = plugin.Off
	}
	e := Entry{ID: newID(), Time: time.Now().UnixMilli(), Plugin: p.ID, Tool: c.Name, From: from.Name, Args: h.cleanArgs(r, c.Args)}
	refuse := func(decision, text string) (func(string), string) {
		e.Decision, e.Status = decision, "refused"
		h.calls.put(e)
		return nil, text
	}
	if level != plugin.Off {
		if why := h.wake(ctx, p.ID, from); why != "" {
			return refuse("asleep", why)
		}
	}
	var w writing
	switch level {
	case plugin.Allow:
		e.Decision = "allow"
		if h.heldIn(p) != nil && p.Rule(c.Name).For(names) != plugin.Allow { // it may change files
			h.free(r)
		}
	case plugin.Ask, plugin.Auto:
		found, sum, writes := h.look(p, ru, c)
		w = h.made.before(p.ID, writes)
		pr := h.store.Plugin(p.ID).Project
		quiet := level == plugin.Ask && pr != nil && pr.Quiet && !h.asked(p, c.Name)
		free := (level == plugin.Auto || quiet) && h.free(r)
		if paired(p) { // the other computer holds it in its folder
			free = level == plugin.Auto
		}
		left := review.Allowed(found, h.store.Plugin(p.ID).Always[c.Name])
		if len(found) == 0 {
			e.Decision = "rule"
			break
		}
		if len(left) == 0 {
			e.Decision = Always
			break
		}
		if free && quiet {
			e.Decision = "folder"
			break
		}
		if free {
			if left = review.Beyond(left); len(left) == 0 {
				e.Decision = "folder"
				break
			}
			if sum = review.Plainly(left, nil); paired(p) {
				sum = review.Held(sum)
			}
		}
		if from.Handed && level == plugin.Auto && review.Quiet(left) {
			e.Decision = "theirs"
			break
		}
		a := question(ru.Note, left, sum, c)
		a.From = from.Name
		if pr != nil && h.projectable(p.ID) && level == plugin.Auto && !free && len(review.Beyond(left)) == 0 {
			a.Tip = plugin.Text{"zh": "你自己打开的 Blender 没关在项目文件夹里，所以还要问你。到页面上点「搬进项目文件夹」，这类事就不再问。",
				"en": "The Blender that you opened yourself is not held in the project folder, so you are asked. Press Move it into the project folder on the page, and this is no longer asked."}
			if who, err := h.opt.Fence.Port(pr.Cage, h.port(p.ID)); err == nil && who == cage.Inside {
				a.Tip = plugin.Text{"zh": "这个 Blender 是软件更新之前打开的，拦不住它删文件，所以还要问你。存好、关掉它，下次再打开就不问了。",
					"en": "This Blender was opened before the last update and could still delete files, so you are asked. Save and close it. The next one that opens does not ask."}
			}
		}
		answer := h.ask(ctx, p, a, c)
		switch answer {
		case Once, Always:
			e.Decision = answer
		case Deny:
			return refuse(answer, "The user refused this call on their computer. Do not repeat it or try another way; ask them what they want.")
		case "timeout":
			return refuse(answer, fmt.Sprintf("Nobody answered on the user's computer in time, so this call was not made. "+
				"Do not repeat it by yourself. Ask the user to be at that computer and to look for the %s window, then try again.", brand.Name))
		case "busy":
			return refuse(answer, "Several calls already wait for the user on their computer. Wait for those first.")
		case "long":
			return refuse(answer, fmt.Sprintf("The arguments are too long for the user to check (more than %d KB). Make smaller calls.", maxShown>>10))
		default:
			return refuse("gone", "cancelled")
		}
	default:
		return refuse("off", "This is switched off in "+brand.Name+" on the user's computer. Only the user can switch it on there.")
	}
	began := time.Now()
	h.calls.put(e)
	return func(problem string) {
		h.made.after(w)
		e.Took, e.Status, e.Detail = time.Since(began).Seconds(), "ok", problem
		e.Args = "" // written with the first half
		if problem != "" {
			e.Status = "error"
		}
		h.calls.put(e)
	}, ""
}

// ask puts a to the user, with everything the call holds.
func (h *Hub) ask(ctx context.Context, p *plugin.Plugin, a *Ask, c bridge.Call) string {
	wait := h.opt.AskTimeout
	if wait == 0 {
		wait = askTimeout
	}
	if c.Quick {
		wait = min(wait, quickTimeout)
	}
	text := Readable(c.Args)
	if len(text) > maxShown {
		return "long"
	}
	a.ID, a.Plugin, a.Name, a.Tool, a.Text = newID(), p.ID, p.Name, c.Name, text
	a.Until, a.answer, a.gone = time.Now().Add(wait).UnixMilli(), make(chan string, 1), make(chan struct{})
	s := &h.asks
	s.mu.Lock()
	n := 0
	for _, o := range s.open {
		if o.Plugin == p.ID {
			n++
		}
	}
	if n >= maxAsks {
		s.mu.Unlock()
		return "busy"
	}
	s.open = append(s.open, a)
	notify := s.notify
	s.mu.Unlock()
	if notify != nil {
		notify(a)
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	other := ""
	select {
	case got := <-a.answer:
		return got
	case <-t.C:
		other = "timeout"
	case <-ctx.Done():
		other = "gone"
	}
	s.mu.Lock()
	s.settle(a, other)
	s.mu.Unlock()
	return <-a.answer // an answer that came at the last moment still counts
}
