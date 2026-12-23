package bridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Remote talks to a Streamable HTTP server. It keeps one session, however many
// callers there are: some servers only hold a limited number of sessions.
type Remote struct {
	url     string
	headers map[string]string
	renew   []string // text in a result that asks for a new session
	client  *http.Client
	info    json.RawMessage
	version string
	next    atomic.Int64

	mu      sync.Mutex
	session string

	once sync.Once
	done chan struct{}
	err  error
}

// ErrStale means the server no longer accepts this connection: it restarted,
// or its address or token changed.
var ErrStale = errors.New("the MCP server refused the connection")

const maxBody = 256 << 20

func OpenRemote(ctx context.Context, url string, headers map[string]string, renew []string, version string) (*Remote, error) {
	r := &Remote{url: url, headers: headers, renew: renew, done: make(chan struct{}), client: &http.Client{
		Transport: &http.Transport{
			// No proxy: a system proxy must not see calls to this computer.
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     60 * time.Second,
		},
		// A redirect could carry the token to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	rep, err := r.Call(ctx, "initialize", initParams(version), nil)
	if err == nil && rep.Error != nil {
		err = fmt.Errorf("initialize: %s", rep.Error)
	}
	if err != nil {
		return nil, err
	}
	if r.version, err = negotiated(rep.Result); err != nil {
		return nil, err
	}
	r.info = rep.Result
	resp, err := r.post(ctx, message{JSONRPC: "2.0", Method: "notifications/initialized"})
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	return r, nil
}

func (r *Remote) Info() json.RawMessage { return r.info }
func (r *Remote) Done() <-chan struct{} { return r.done }
func (r *Remote) Err() error            { return r.err }

func (r *Remote) fail(err error) { r.once.Do(func() { r.err = err; close(r.done) }) }

func (r *Remote) Close() {
	r.mu.Lock()
	id := r.session
	r.mu.Unlock()
	if id != "" { // give the session back
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if req, err := http.NewRequestWithContext(ctx, http.MethodDelete, r.url, nil); err == nil {
			r.decorate(req)
			if resp, err := r.client.Do(req); err == nil {
				resp.Body.Close()
			}
		}
	}
	r.fail(ErrClosed)
	r.client.CloseIdleConnections()
}

func (r *Remote) decorate(req *http.Request) {
	for k, v := range r.headers {
		if strings.EqualFold(k, "Host") && v != "" {
			req.Host = v // Go takes it from here and not from the headers
		} else if v != "" {
			req.Header.Set(k, v)
		}
	}
	if r.version != "" {
		req.Header.Set("MCP-Protocol-Version", r.version)
	}
	r.mu.Lock()
	if r.session != "" {
		req.Header.Set("Mcp-Session-Id", r.session)
	}
	r.mu.Unlock()
}

func (r *Remote) post(ctx context.Context, m message) (*http.Response, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	r.decorate(req)
	resp, err := r.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			r.fail(ErrStale)
			return nil, ErrStale
		}
		return nil, err
	}
	if resp.StatusCode < 300 {
		return resp, nil
	}
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	resp.Body.Close()
	err = fmt.Errorf("HTTP %d from the MCP server: %.300s", resp.StatusCode, bytes.TrimSpace(text))
	switch code := resp.StatusCode; {
	case code == http.StatusUnauthorized, code == http.StatusForbidden, code == http.StatusNotFound,
		code == http.StatusBadRequest && bytes.Contains(bytes.ToLower(text), []byte("session")):
		// A new token, or a session it no longer knows. The request was not run.
		err = fmt.Errorf("%w: %w", ErrStale, err)
		r.fail(err)
	}
	return nil, err
}

func (r *Remote) Call(ctx context.Context, method string, params json.RawMessage, n Notify) (Reply, error) {
	select {
	case <-r.done:
		return Reply{}, r.err
	default:
	}
	params, _, n = swapToken(params, n)
	id := strconv.FormatInt(r.next.Add(1), 10)
	resp, err := r.post(ctx, message{JSONRPC: "2.0", ID: json.RawMessage(id), Method: method, Params: params})
	if err != nil {
		return Reply{}, err
	}
	defer resp.Body.Close()
	if s := resp.Header.Get("Mcp-Session-Id"); s != "" && method == "initialize" {
		r.mu.Lock()
		r.session = s
		r.mu.Unlock()
	}
	var out *Reply
	take := func(b []byte) {
		var m message
		if json.Unmarshal(b, &m) != nil {
			return
		}
		switch {
		case m.Method != "" && m.ID != nil:
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if resp, err := r.post(ctx, answerServer(m)); err == nil {
					resp.Body.Close()
				}
			}()
		case m.Method == "notifications/progress":
			if n != nil {
				n(m.Method, m.Params)
			}
		case m.Method == "" && string(m.ID) == id:
			if isNull(m.Error) {
				m.Error = nil
			}
			out = &Reply{Result: m.Result, Error: m.Error}
		}
	}
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if kind == "text/event-stream" {
		err = events(io.LimitReader(resp.Body, maxBody), func(b []byte) bool { take(b); return out == nil })
	} else {
		var b []byte
		if b, err = io.ReadAll(io.LimitReader(resp.Body, maxBody)); err == nil {
			take(b)
		}
	}
	if out != nil {
		for _, text := range r.renew {
			if bytes.Contains(out.Result, []byte(text)) || bytes.Contains(out.Error, []byte(text)) {
				r.fail(ErrStale)
				return *out, ErrStale
			}
		}
		return *out, nil
	}
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	if err == nil {
		err = errors.New("the MCP server sent no answer")
	}
	return Reply{}, err
}

// events reads a server-sent event stream until each returns false.
func events(r io.Reader, each func([]byte) bool) error {
	br := bufio.NewReaderSize(r, 1<<16)
	var data []string
	for {
		line, err := br.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if v, ok := strings.CutPrefix(line, "data:"); ok {
			data = append(data, strings.TrimPrefix(v, " "))
		}
		if (line == "" || err != nil) && len(data) > 0 {
			if !each([]byte(strings.Join(data, "\n"))) {
				return nil
			}
			data = nil
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Watch ends the connection when the server's port closes, so that a program
// the user closes shows as closed without waiting for the next call.
func (r *Remote) Watch(addr string, listening func(string) bool) {
	misses := 0
	for {
		select {
		case <-r.done:
			return
		case <-time.After(5 * time.Second):
		}
		if listening(addr) {
			misses = 0
		} else if misses++; misses >= 2 {
			r.fail(ErrStale)
			return
		}
	}
}
