package hub

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"hub.local/internal/bridge"
)

const (
	keepCalls   = 200
	maxCallArgs = 64 << 10
	callsRotate = 10 << 20
)

// Entry is one call in the record: what was asked for, who decided and how it
// ended. It is written before the call is passed on and again when it is over,
// so a call that takes this program down with it is on record too.
type Entry struct {
	ID       string  `json:"id"`
	Time     int64   `json:"time"` // unix time in ms
	Plugin   string  `json:"plugin"`
	Tool     string  `json:"tool"`
	From     string  `json:"from,omitempty"` // the connection, unless it used the plugin's own token
	Decision string  `json:"decision"`       // allow, rule, always, theirs, once, deny, timeout, off, busy, long, gone
	Status   string  `json:"status"`         // empty while it runs; ok, error, refused
	Detail   string  `json:"detail,omitempty"`
	Took     float64 `json:"took,omitempty"` // seconds
	Args     string  `json:"args,omitempty"` // JSON, cut when long
}

type calls struct {
	path string
	off  func() bool // the user wants no record
	mu   sync.Mutex
	list []Entry
}

func openCalls(dir string) *calls {
	os.MkdirAll(dir, 0o700)
	c := &calls{path: filepath.Join(dir, "calls.jsonl")}
	f, err := os.Open(c.path)
	if err != nil {
		return c
	}
	defer f.Close()
	r := bufio.NewScanner(f)
	r.Buffer(nil, 4<<20)
	for r.Scan() {
		var e Entry
		if json.Unmarshal(r.Bytes(), &e) == nil && e.ID != "" {
			c.keep(e)
		}
	}
	for i := range c.list {
		if c.list[i].Status == "" {
			c.list[i].Status = "unknown" // this program ended first
		}
	}
	return c
}

func (c *calls) keep(e Entry) {
	for i := len(c.list) - 1; i >= 0; i-- {
		if c.list[i].ID == e.ID {
			if e.Args == "" {
				e.Args = c.list[i].Args
			}
			c.list[i] = e
			return
		}
	}
	c.list = append(c.list, e)
	if len(c.list) > keepCalls {
		c.list = append([]Entry(nil), c.list[len(c.list)-keepCalls:]...)
	}
}

func (c *calls) put(e Entry) {
	if c.off != nil && c.off() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keep(e)
	if info, err := os.Stat(c.path); err == nil && info.Size() > callsRotate {
		os.Rename(c.path, c.path+".1")
	}
	b, _ := bridge.Encode(e)
	if f, err := os.OpenFile(c.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		f.Write(append(b, '\n'))
		f.Close()
	}
}

// last is the latest call of each plugin, without its arguments.
func (c *calls) last() map[string]*Entry {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]*Entry{}
	for _, e := range c.list {
		e.Args = ""
		out[e.Plugin] = &e
	}
	return out
}

// Calls lists the latest calls, newest first, without their arguments.
func (h *Hub) Calls() []Entry {
	h.calls.mu.Lock()
	defer h.calls.mu.Unlock()
	out := make([]Entry, 0, len(h.calls.list))
	for i := len(h.calls.list) - 1; i >= 0; i-- {
		e := h.calls.list[i]
		e.Args = ""
		out = append(out, e)
	}
	return out
}

// CallArgs gives the arguments of one call the way they are shown to the user.
func (h *Hub) CallArgs(id string) (string, error) {
	h.calls.mu.Lock()
	defer h.calls.mu.Unlock()
	for _, e := range h.calls.list {
		if e.ID == id {
			var a map[string]any
			d := json.NewDecoder(strings.NewReader(e.Args))
			d.UseNumber()
			if d.Decode(&a) != nil {
				return plain(e.Args), nil
			}
			return Readable(a), nil
		}
	}
	return "", errors.New("no such call")
}

var secretName = regexp.MustCompile(`(?i)passw|secret|token|api_?key|authorization|credential`)

// cleanArgs writes arguments for the record. Secrets this program knows, and
// values whose name says that they are one, are left out.
func (h *Hub) cleanArgs(r *runner, args map[string]any) string {
	known := h.store.tokens()
	var clean func(v any) any
	clean = func(v any) any {
		switch v := v.(type) {
		case string:
			for _, t := range known {
				v = strings.ReplaceAll(v, t, "***")
			}
			return r.log.mask(v)
		case []any:
			out := make([]any, len(v))
			for i := range v {
				out[i] = clean(v[i])
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(v))
			for k, x := range v {
				if s, ok := x.(string); ok && s != "" && secretName.MatchString(k) {
					x = "***"
				}
				out[k] = clean(x)
			}
			return out
		}
		return v
	}
	if args == nil {
		args = map[string]any{}
	}
	b, _ := bridge.Encode(clean(args))
	if len(b) > maxCallArgs {
		return strings.ToValidUTF8(string(b[:maxCallArgs]), "") + " …"
	}
	return string(b)
}
