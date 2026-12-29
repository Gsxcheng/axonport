package hub

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/plugin"
)

// Connection is an AI, or whatever else calls, with a token of its own. The
// token is all that tells one caller from another: what a caller says about
// itself proves nothing, and everyone behind a gateway comes with the token
// that the gateway holds.
type Connection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Handed says that the user leaves the review of ordinary calls to the
	// program at the other end. Nobody here can see whether that one looks.
	Handed bool `json:"handed"`
}

const (
	maxConnections = 20
	maxConnName    = 40
)

func connKey(plugin, conn string) string { return plugin + "/" + conn } // no plugin ID holds a slash

// Who finds the connection that a token belongs to. The plugin's own token
// gives the empty one, which can never be handed over.
func (s *Store) Who(id, token string) (Connection, bool) {
	own, err := s.Token(id)
	if err != nil || token == "" {
		return Connection{}, false
	}
	got := sha256.Sum256([]byte(token))
	is := func(want string) bool {
		b := sha256.Sum256([]byte(want))
		return want != "" && subtle.ConstantTimeCompare(got[:], b[:]) == 1
	}
	if is(own) {
		return Connection{}, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.cfg.Plugins[id]
	if p == nil {
		return Connection{}, false
	}
	for _, c := range p.Connections {
		if t, err := unseal(s.sec.Tokens[connKey(id, c.ID)]); err == nil && is(t) {
			return c, true
		}
	}
	return Connection{}, false
}

// ConnToken returns the token of a connection.
func (s *Store) ConnToken(id, conn string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sec.Tokens[connKey(id, conn)]
	if !ok || conn == "" {
		return "", errors.New("no such connection")
	}
	return unseal(v)
}

// Connect makes a connection. It starts with the user asked, as always.
func (h *Hub) Connect(id, name string) (Connection, string, error) {
	name = first(plain(name), maxConnName)
	if !h.Has(id) {
		return Connection{}, "", errors.New("no such plugin")
	}
	if name == "" {
		return Connection{}, "", plugin.NewProblem("先起个名字", "It needs a name")
	}
	c := Connection{ID: newID(), Name: name}
	s := h.store
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.plugin(id)
	if len(p.Connections) >= maxConnections {
		return Connection{}, "", plugin.NewProblem("太多了，先移除几个不用的", "There are too many, remove some first")
	}
	if slices.ContainsFunc(p.Connections, func(o Connection) bool { return strings.EqualFold(o.Name, name) }) {
		return Connection{}, "", plugin.NewProblem("已经有一个叫这个名字的", "There is one of this name already")
	}
	t, err := s.newToken(connKey(id, c.ID), "")
	if err != nil {
		return Connection{}, "", err
	}
	p.Connections = append(slices.Clone(p.Connections), c) // Plugin hands out the old list
	return c, t, s.save()
}

// HandOver sets whether the user leaves ordinary calls of a connection to the
// reviewer at its other end. Only the page on this computer reaches this.
func (h *Hub) HandOver(id, conn string, on bool) error {
	if on && h.store.IsOff(FeatureHand) {
		return errHandOff
	}
	found, all := false, slices.ContainsFunc(h.store.AIs(), func(a AI) bool { return a.ID == conn })
	err := h.store.Update(id, func(p *PluginConfig) {
		p.Connections = slices.Clone(p.Connections)
		for i := range p.Connections {
			if p.Connections[i].ID == conn {
				p.Connections[i].Handed, found = on, true
			}
		}
		if all {
			p.Handed, found = slices.DeleteFunc(slices.Clone(p.Handed), func(id string) bool { return id == conn }), true
			if on {
				p.Handed = append(p.Handed, conn)
			}
		}
	})
	if !found {
		return errors.New("no such connection")
	}
	return err
}

// Disconnect drops a connection; its token stops working at once.
func (h *Hub) Disconnect(id, conn string) error {
	s := h.store
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.cfg.Plugins[id]
	if p == nil || !slices.ContainsFunc(p.Connections, func(c Connection) bool { return c.ID == conn }) {
		return errors.New("no such connection")
	}
	p.Connections = slices.DeleteFunc(slices.Clone(p.Connections), func(c Connection) bool { return c.ID == conn })
	delete(s.sec.Tokens, connKey(id, conn))
	return errors.Join(s.save(), s.saveSecrets())
}

// used remembers when each connection last came, and what it called itself.
// That helps to tell which one is which, and nothing is decided by it.
type used struct {
	mu   sync.Mutex
	list map[string]seen
}

type seen struct {
	at    int64
	agent string
}

func (u *used) now(id, conn string, h http.Header) {
	agent := h.Get("X-Forwarded-User-Agent") // from a gateway, which passes on what its caller said
	if agent == "" {
		agent = h.Get("User-Agent")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.list == nil {
		u.list = map[string]seen{}
	}
	u.list[connKey(id, conn)] = seen{time.Now().UnixMilli(), first(plain(agent), maxConnName)}
}

func (u *used) of(id, conn string) (int64, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := u.list[connKey(id, conn)]
	return s.at, s.agent
}
