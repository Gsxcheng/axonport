package hub

import (
	"context"
	"sync"
	"time"

	"hub.local/internal/fetch"
)

// Newer says that a plugin's Git address holds another version of it.
type Newer struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
}

type updates struct {
	work sync.Mutex // one look at a time

	mu      sync.Mutex
	found   map[string]seenAt // by plugin
	looked  time.Time
	looking bool
}

// seenAt is what an address held at a commit, next to what was in place then.
type seenAt struct {
	commit, digest string
	newer          *Newer // nil when it is the same
}

func (u *updates) of(id, digest string) *Newer {
	u.mu.Lock()
	defer u.mu.Unlock()
	if s, ok := u.found[id]; ok && s.digest == digest {
		return s.newer
	}
	return nil
}

func (u *updates) keep(id string, s seenAt) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.found == nil {
		u.found = map[string]seenAt{}
	}
	u.found[id] = s
}

func (u *updates) when() (int64, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.looked.IsZero() {
		return 0, u.looking
	}
	return u.looked.UnixMilli(), u.looking
}

// CheckPlugins looks at the place of every plugin that came from one. It says
// how many have something new, and which could not be asked. Nothing changes.
func (h *Hub) CheckPlugins(ctx context.Context) (found int, failed []string) {
	h.updates.work.Lock()
	defer h.updates.work.Unlock()
	mark := func(on bool) { h.updates.mu.Lock(); h.updates.looking = on; h.updates.mu.Unlock() }
	mark(true)
	defer mark(false)
	h.mu.Lock()
	var rs []*runner
	for _, r := range h.runners {
		rs = append(rs, r)
	}
	h.mu.Unlock()
	for _, r := range rs {
		r.mu.Lock()
		p := r.plug
		r.mu.Unlock()
		from := h.store.Plugin(p.ID).Source
		var n *Newer
		var err error
		switch {
		case from != nil && from.Kind == "git":
			n, err = h.newer(ctx, p.ID, p.Digest, *from)
		case from != nil && from.Kind == registered:
			n, err = h.newerInCatalogue(ctx, p, from.URL)
		default:
			continue
		}
		if err != nil {
			h.Log.Print("update of " + p.ID + ": " + err.Error())
			failed = append(failed, p.Name)
		} else if n != nil {
			found++
		}
	}
	h.updates.mu.Lock()
	h.updates.looked = time.Now()
	h.updates.mu.Unlock()
	return found, failed
}

func (h *Hub) newer(ctx context.Context, id, digest string, from Source) (*Newer, error) {
	a, err := fetch.ParseAddress(from.URL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	// Most of the time nothing changed, and asking for the commit is enough.
	commit, err := fetch.Head(ctx, a)
	if err != nil {
		return nil, err
	}
	keep := func(n *Newer) *Newer { h.updates.keep(id, seenAt{commit, digest, n}); return n }
	h.updates.mu.Lock()
	was, ok := h.updates.found[id]
	h.updates.mu.Unlock()
	if commit != "" && ok && was.commit == commit && was.digest == digest {
		return was.newer, nil
	}
	if commit != "" && commit == from.Commit {
		return keep(nil), nil
	}
	// The repository changed, but perhaps not this plugin.
	v, err := h.PrepareUpdate(ctx, id)
	if err != nil {
		return nil, err
	}
	defer h.Discard(v.Stage)
	if v.Same {
		return keep(nil), nil
	}
	return keep(&Newer{v.Version, v.From.Commit}), nil
}

// Idle says whether no call is on its way or waits for an answer, and none was
// made for a while.
func (h *Hub) Idle(since time.Duration) bool {
	if len(h.Asks()) > 0 {
		return false
	}
	h.calls.mu.Lock()
	defer h.calls.mu.Unlock()
	for _, e := range h.calls.list {
		if e.Status == "" || time.Since(time.UnixMilli(e.Time)) < since {
			return false
		}
	}
	return true
}
