package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/brand"
)

// Many serves several plugins to one client as a single server.
type Many struct {
	Version string
	Note    string // about what is there, told to the model at the start
	// Tools lists all of them, under the names that Find understands.
	Tools func(context.Context) []json.RawMessage
	// Find gives the plugin that a tool belongs to and the tool's own name.
	Find func(tool string) (*Endpoint, string)
	// Own answers the tools of this program itself.
	Own func(tool string, args json.RawMessage) (text string, ok bool)
	// Changed gives a channel that closes when there may be other tools.
	Changed   func() <-chan struct{}
	KeepAlive time.Duration
}

func (s *Many) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		s.listen(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, message{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: rpcError(-32600, "request too large")})
		return
	}
	var m message
	var params struct {
		Name            string          `json:"name"`
		Arguments       json.RawMessage `json:"arguments"`
		ProtocolVersion string          `json:"protocolVersion"`
	}
	json.Unmarshal(body, &m)
	json.Unmarshal(m.Params, &params)
	ok := func(v any) {
		b, _ := Encode(v)
		writeJSON(w, http.StatusOK, message{JSONRPC: "2.0", ID: m.ID, Result: b})
	}
	if m.JSONRPC == "2.0" && m.ID != nil {
		switch m.Method {
		case "initialize":
			v := Versions[0]
			if slices.Contains(Versions, params.ProtocolVersion) {
				v = params.ProtocolVersion
			}
			ok(map[string]any{
				"protocolVersion": v,
				"capabilities":    map[string]any{"tools": map[string]bool{"listChanged": true}},
				"serverInfo":      map[string]string{"name": brand.ID, "title": brand.Name, "version": s.Version},
				"instructions":    strings.TrimSpace(s.Note + "\n\n" + askNote),
			})
			return
		case "tools/list":
			ok(map[string]any{"tools": append([]json.RawMessage{}, s.Tools(r.Context())...)})
			return
		case "tools/call":
			if text, own := s.Own(params.Name, params.Arguments); own {
				ok(map[string]any{"content": []map[string]string{{"type": "text", "text": text}}})
				return
			}
			e, tool := s.Find(params.Name)
			if e == nil {
				res, _ := refusal(m.Method, "There is no tool "+params.Name+" in "+brand.Name+" now. Its plugin may have been switched off or removed.")
				ok(res)
				return
			}
			var p map[string]json.RawMessage
			json.Unmarshal(m.Params, &p)
			p["name"], _ = json.Marshal(tool)
			m.Params, _ = Encode(p)
			body, _ = Encode(m)
			s.pass(e, w, r, body)
			return
		case "ping", "server/discover":
		default:
			writeJSON(w, http.StatusOK, message{JSONRPC: "2.0", ID: m.ID, Error: rpcError(-32601, "method not found")})
			return
		}
	}
	// What needs no plugin is answered the same as for one.
	s.pass(&Endpoint{}, w, r, body)
}

func (s *Many) pass(e *Endpoint, w http.ResponseWriter, r *http.Request, body []byte) {
	r = r.Clone(r.Context())
	r.Body = io.NopCloser(bytes.NewReader(body))
	e.ServeHTTP(w, r)
}

// listen tells a client when there are other tools, for as long as it listens.
func (s *Many) listen(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// Taken before each word to the client, so that a change that comes while
	// it is on its way is told as well.
	changed := s.Changed()
	io.WriteString(w, ": here\n\n")
	rc.Flush()
	t := time.NewTicker(s.KeepAlive)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
			io.WriteString(w, ": here\n\n")
		case <-changed:
			changed = s.Changed()
			b, _ := json.Marshal(message{JSONRPC: "2.0", Method: "notifications/tools/list_changed"})
			io.WriteString(w, "event: message\ndata: "+string(b)+"\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}

// Signal is closed and made anew each time something changes.
type Signal struct {
	mu sync.Mutex
	c  chan struct{}
}

func (s *Signal) Wait() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c == nil {
		s.c = make(chan struct{})
	}
	return s.c
}

func (s *Signal) Fire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		close(s.c)
		s.c = nil
	}
}
