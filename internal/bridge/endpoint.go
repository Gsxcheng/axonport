package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Endpoint serves one plugin to MCP clients.
type Endpoint struct {
	// Backend gives the open connection, or an error to show the caller. While
	// the server is still starting it waits, longer when quick is false: then
	// the caller gets signs of life in the meantime.
	Backend func(quick bool) (Backend, error)
	// Visible says whether a tool is shown to callers.
	Visible func(tool string) bool
	// Asks says whether a tool may wait for the user, who then sees the reason
	// that the caller gives.
	Asks func(tool string) bool
	// Hint says what is known here about what a tool does.
	Hint func(tool string) Hint
	// Gate is asked about every call.
	Gate Gate
	// Note is told to the model at the start, after the server's own words.
	Note string
	// Log records one finished request, without its arguments.
	Log func(what string, took time.Duration, err string)
	// Timing, changed only by tests.
	StreamAfter, KeepAlive time.Duration
}

const maxRequest = 64 << 20

func writeJSON(w http.ResponseWriter, status int, m message) {
	b, _ := json.Marshal(m)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(b)
}

func (e *Endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		// There is no session and nothing to push, so GET and DELETE have no use.
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, message{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: rpcError(-32600, "request too large")})
		return
	}
	var m message
	if err := json.Unmarshal(body, &m); err != nil || m.JSONRPC != "2.0" {
		text := "not a JSON-RPC message"
		if bytes.HasPrefix(bytes.TrimSpace(body), []byte("[")) {
			text = "batches are not supported"
		}
		writeJSON(w, http.StatusBadRequest, message{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: rpcError(-32600, text)})
		return
	}
	if v := r.Header.Get("MCP-Protocol-Version"); v != "" && m.Method != "initialize" && !slices.Contains(Versions, v) {
		// Deliberately not the error code of the stateless revision: that would
		// tell a newer client that this server speaks it too.
		id := m.ID
		if id == nil {
			id = json.RawMessage("null")
		}
		writeJSON(w, http.StatusBadRequest, message{JSONRPC: "2.0", ID: id, Error: rpcError(-32600, "protocol version "+v+" is not supported, start with initialize")})
		return
	}
	if m.ID == nil || m.Method == "" {
		w.WriteHeader(http.StatusAccepted) // notifications and answers
		return
	}
	switch m.Method {
	case "ping":
		writeJSON(w, http.StatusOK, message{JSONRPC: "2.0", ID: m.ID, Result: json.RawMessage(`{}`)})
		return
	case "server/discover":
		writeJSON(w, http.StatusBadRequest, message{JSONRPC: "2.0", ID: m.ID, Error: rpcError(-32601, "method not found, start with initialize")})
		return
	}

	started := time.Now()
	what := m.Method
	var call *Call
	if gated[m.Method] != nil {
		c, params, err := readCall(m.Method, m.Params)
		if err != nil {
			writeJSON(w, http.StatusOK, message{JSONRPC: "2.0", ID: m.ID, Error: rpcError(-32602, err.Error())})
			return
		}
		m.Params, call = params, &c
		if m.Method == "tools/call" {
			what += " " + c.Name
		}
	} else if m.Method != "initialize" && !slices.Contains(passed, m.Method) {
		writeJSON(w, http.StatusOK, message{JSONRPC: "2.0", ID: m.ID, Error: rpcError(-32601, "method not found")})
		return
	}
	e.relay(w, r, m, call, what, started)
}

// relay passes one request on. A quick answer goes back as plain JSON. A slow
// one, or one with progress, becomes an event stream with a sign of life every
// few seconds, because proxies on the way give up on a silent connection.
func (e *Endpoint) relay(w http.ResponseWriter, r *http.Request, m message, call *Call, what string, started time.Time) {
	accept := r.Header.Get("Accept")
	canStream := strings.Contains(accept, "text/event-stream")
	var mu sync.Mutex
	streaming, ended := false, false
	rc := http.NewResponseController(w)
	send := func(text string) { // with mu held
		if !streaming {
			streaming = true
			h := w.Header()
			h.Set("Content-Type", "text/event-stream")
			h.Set("Cache-Control", "no-cache, no-transform")
			h.Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
		}
		io.WriteString(w, text)
		rc.Flush()
	}
	event := func(m message) string {
		b, _ := json.Marshal(m)
		return "event: message\ndata: " + string(b) + "\n\n"
	}
	var notify Notify
	if canStream {
		notify = func(method string, params json.RawMessage) {
			mu.Lock()
			defer mu.Unlock()
			if !ended {
				send(event(message{JSONRPC: "2.0", Method: method, Params: params}))
			}
		}
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			t := time.NewTimer(e.StreamAfter)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					mu.Lock()
					if !ended {
						send(": working\n\n")
					}
					mu.Unlock()
					t.Reset(e.KeepAlive)
				}
			}
		}()
	}
	var rep Reply
	done, refused, away := func(string) {}, "", false
	b, err := e.Backend(!canStream)
	if away = err != nil; !away && call != nil {
		call.Quick = !canStream
		if done, refused = e.Gate(r.Context(), *call); refused == "" {
			b, err = e.Backend(!canStream) // it may have been restarted while the user was asked
		}
	}
	switch {
	case away:
	case err == nil && m.Method == "initialize":
		rep.Result = greeting(b.Info(), m.Params, e.Note)
	case refused != "":
		rep.Result, rep.Error = refusal(m.Method, refused)
	case err == nil:
		rep, err = b.Call(r.Context(), m.Method, m.Params, notify)
	}
	if errors.Is(err, ErrStale) {
		// The server was restarted, or wants a new session. Try once more.
		if b, err = e.Backend(!canStream); err == nil {
			rep, err = b.Call(r.Context(), m.Method, m.Params, notify)
		}
		if errors.Is(err, ErrStale) && (rep.Result != nil || rep.Error != nil) {
			err = nil
		}
	}
	mu.Lock()
	defer mu.Unlock()
	ended = true
	out := message{JSONRPC: "2.0", ID: m.ID, Result: rep.Result, Error: rep.Error}
	status, problem := http.StatusOK, ""
	switch {
	case errors.Is(err, context.Canceled):
		e.Log(what, time.Since(started), "the caller hung up")
		done("the caller hung up")
		return
	case away && m.Method == "tools/call": // as a result, so that the model reads it
		problem = err.Error()
		out.Result, out.Error = refusal(m.Method, problem)
	case err != nil && away:
		problem = err.Error()
		out.Result, out.Error, status = nil, rpcError(-32000, problem), http.StatusServiceUnavailable
	case err != nil:
		problem = err.Error()
		out.Result, out.Error, status = nil, rpcError(-32000, problem), http.StatusBadGateway
	case refused != "":
		problem = "not passed on: " + refused
	case rep.Error != nil || isError(rep.Result):
		problem = "error from the MCP server"
	case m.Method == "tools/list":
		out.Result = e.filter(rep.Result)
	}
	e.Log(what, time.Since(started), problem)
	if refused == "" && !away {
		done(problem)
	}
	if streaming || (canStream && !strings.Contains(accept, "application/json") && !strings.Contains(accept, "*/*")) {
		send(event(out))
		return
	}
	writeJSON(w, status, out)
}

func (e *Endpoint) filter(result json.RawMessage) json.RawMessage {
	var page map[string]json.RawMessage
	var tools []json.RawMessage
	if json.Unmarshal(result, &page) != nil || json.Unmarshal(page["tools"], &tools) != nil {
		return result
	}
	kept := []json.RawMessage{}
	for _, t := range tools {
		var n struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(t, &n) == nil && e.Visible(n.Name) {
			if e.Asks != nil && e.Asks(n.Name) {
				t = withReason(t)
			}
			if e.Hint != nil {
				t = withHints(t, e.Hint(n.Name))
			}
			kept = append(kept, t)
		}
	}
	page["tools"], _ = json.Marshal(kept)
	out, err := json.Marshal(page)
	if err != nil {
		return result
	}
	return out
}

// greeting answers initialize from what the server said when it was opened,
// without the features that need a connection of the caller's own.
func greeting(info, params json.RawMessage, note string) json.RawMessage {
	var out, caps map[string]json.RawMessage
	var ask struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	json.Unmarshal(params, &ask)
	if json.Unmarshal(info, &out) != nil {
		return info
	}
	v := Versions[0]
	if slices.Contains(Versions, ask.ProtocolVersion) {
		v = ask.ProtocolVersion
	}
	out["protocolVersion"], _ = json.Marshal(v)
	if json.Unmarshal(out["capabilities"], &caps) == nil {
		for _, name := range []string{"logging", "completions", "tasks", "experimental"} {
			delete(caps, name)
		}
		for name, c := range caps {
			var f map[string]json.RawMessage
			if json.Unmarshal(c, &f) == nil && f != nil {
				delete(f, "listChanged")
				delete(f, "subscribe")
				caps[name], _ = json.Marshal(f)
			}
		}
		out["capabilities"], _ = json.Marshal(caps)
	}
	// Tell the model, so that it neither gives up while the user reads nor
	// tries again after a no.
	var own string
	json.Unmarshal(out["instructions"], &own)
	out["instructions"], _ = Encode(strings.TrimSpace(strings.TrimSpace(own+"\n\n"+askNote) + "\n\n" + note))
	b, _ := json.Marshal(out)
	return b
}

const askNote = "Some calls wait until the user approves them on their own computer, for up to two minutes. " +
	"Say what a call will do before you make it. If the user refuses or does not answer, do not repeat the call " +
	"or look for another way to the same result; ask them first."

// Tools gives every tool that callers see, worded as they get it. It does not
// wait long for a server that is still starting.
func (e *Endpoint) Tools(ctx context.Context) ([]json.RawMessage, error) {
	b, err := e.Backend(true)
	if err != nil {
		return nil, err
	}
	var out []json.RawMessage
	params := json.RawMessage(`{}`)
	for range 50 {
		r, err := b.Call(ctx, "tools/list", params, nil)
		if errors.Is(err, ErrStale) {
			if b, err = e.Backend(true); err == nil {
				r, err = b.Call(ctx, "tools/list", params, nil)
			}
		}
		if err != nil {
			return nil, err
		}
		if r.Error != nil {
			return nil, errors.New("tools/list: " + string(r.Error))
		}
		var page struct {
			Tools      []json.RawMessage `json:"tools"`
			NextCursor string            `json:"nextCursor"`
		}
		if err := json.Unmarshal(e.filter(r.Result), &page); err != nil {
			return nil, err
		}
		out = append(out, page.Tools...)
		if page.NextCursor == "" {
			break
		}
		params, _ = json.Marshal(map[string]string{"cursor": page.NextCursor})
	}
	return out, nil
}

// Words is what the server says about itself, with the note behind it.
func (e *Endpoint) Words() string {
	b, err := e.Backend(true)
	if err != nil {
		return ""
	}
	var info struct{ Instructions string }
	json.Unmarshal(b.Info(), &info)
	return strings.TrimSpace(strings.TrimSpace(info.Instructions) + "\n\n" + e.Note)
}
