package pair

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hub.local/internal/bridge"
)

// client talks to one helper. Its certificate must be the one that was seen
// when they paired; pin is empty only while pairing.
func client(self *Self, pin string, seen *string) *http.Client {
	cfg := &tls.Config{Certificates: []tls.Certificate{self.Cert}, MinVersion: tls.VersionTLS13,
		InsecureSkipVerify: true, // the certificate is checked here instead, against the pin
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("no certificate")
			}
			fp := Fingerprint(raw[0])
			if seen != nil {
				*seen = fp
			}
			if pin != "" && fp != pin {
				return errors.New("this is not the computer that was paired: its key is another")
			}
			return nil
		}}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, Proxy: nil,
		DialContext: (&net.Dialer{Timeout: 8 * time.Second}).DialContext, ResponseHeaderTimeout: 3 * time.Minute, IdleConnTimeout: time.Minute},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Address makes host or host:port into one with the port.
func Address(s string) (string, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s = strings.TrimSuffix(s, "/")
	if s == "" {
		return "", errors.New("no address")
	}
	if _, _, err := net.SplitHostPort(s); err != nil {
		s = net.JoinHostPort(strings.Trim(s, "[]"), strconv.Itoa(DefaultPort))
	}
	host, _, _ := net.SplitHostPort(s)
	if strings.ContainsAny(host, "/?#@ ") {
		return "", fmt.Errorf("%s is not an address", s)
	}
	return s, nil
}

// Refusal is a helper's no, in words for the user.
type Refusal struct{ Why string }

func (r *Refusal) Error() string { return "the other computer said no: " + r.Why }

// PairWith asks a helper to pair, with the code that it shows. It waits for
// the user's yes over there.
func PairWith(ctx context.Context, self *Self, addr, code, name string) (Peer, error) {
	addr, err := Address(addr)
	if err != nil {
		return Peer{}, err
	}
	code = strings.Join(strings.Fields(code), "")
	var seen string
	c := client(self, "", &seen)
	// The handshake comes first, so that the proof can name the helper.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", addr, c.Transport.(*http.Transport).TLSClientConfig)
	if err != nil {
		return Peer{}, err
	}
	conn.Close()
	helper := seen
	body, _ := json.Marshal(pairRequest{Name: name, System: System(), Proof: proof(code, "main", self.FP, helper)})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+addr+"/pair", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c = client(self, helper, nil)
	resp, err := c.Do(req)
	if err != nil {
		return Peer{}, err
	}
	defer resp.Body.Close()
	var a pairReply
	json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&a)
	if resp.StatusCode != 200 {
		if a.Error == "" {
			a.Error = resp.Status
		}
		return Peer{}, &Refusal{a.Error}
	}
	if !fits(a.Proof, proof(code, "helper", helper, self.FP)) {
		return Peer{}, errors.New("the other computer does not know the code; another one may be in between")
	}
	return Peer{ID: Short(helper), Name: clip(a.Name, 60), FP: helper, Addr: addr, System: clip(a.System, 20), Shell: clip(a.Shell, 20), Since: time.Now()}, nil
}

// Forget tells a helper that it is no longer used. It forgets this computer
// whether or not the call reaches it; the caller forgets the helper.
func Forget(ctx context.Context, self *Self, p Peer) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.Addr+"/forget", nil)
	resp, err := client(self, p.FP, nil).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Link is the connection to one helper, as an MCP server for the hub. Two of
// its tools it does itself, because the files are here.
type Link struct {
	self   *Self
	peer   Peer
	local  func() (string, error) // the project folder on this computer
	c      *http.Client
	info   json.RawMessage
	next   atomic.Int64
	done   chan struct{}
	once   sync.Once
	err    error
	cancel context.CancelFunc
}

type Reply = bridge.Reply

func Open(ctx context.Context, self *Self, p Peer, local func() (string, error), version string) (*Link, error) {
	l := &Link{self: self, peer: p, local: local, c: client(self, p.FP, nil), done: make(chan struct{})}
	params, _ := json.Marshal(map[string]any{"protocolVersion": versions[0], "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "AxonPort", "version": version}})
	rep, err := l.post(ctx, "initialize", params)
	if err != nil {
		return nil, err
	}
	if rep.Error != nil {
		return nil, fmt.Errorf("initialize: %s", rep.Error)
	}
	l.info = rep.Result
	pctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	go l.watch(pctx)
	return l, nil
}

func (l *Link) Info() json.RawMessage { return l.info }
func (l *Link) Done() <-chan struct{} { return l.done }
func (l *Link) Err() error            { return l.err }
func (l *Link) fail(err error)        { l.once.Do(func() { l.err = err; close(l.done) }) }
func (l *Link) Close() {
	if l.cancel != nil {
		l.cancel()
	}
	l.fail(errors.New("closed"))
	l.c.CloseIdleConnections()
}

// watch notices when the helper is gone.
func (l *Link) watch(ctx context.Context) {
	misses := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err := l.post(c, "ping", json.RawMessage(`{}`))
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			misses = 0
			continue
		}
		if misses++; misses >= 2 {
			l.fail(fmt.Errorf("the other computer does not answer: %w", err))
			return
		}
	}
}

func (l *Link) url(p string) string { return "https://" + l.peer.Addr + p }

func (l *Link) post(ctx context.Context, method string, params json.RawMessage) (Reply, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": l.next.Add(1), "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.url("/mcp"), bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := l.c.Do(req)
	if err != nil {
		return Reply{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return Reply{}, errors.New("the other computer no longer knows this one: pair again")
	}
	if resp.StatusCode != 200 {
		return Reply{}, fmt.Errorf("the other computer answered %s", resp.Status)
	}
	var m struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&m); err != nil {
		return Reply{}, err
	}
	return Reply{Result: m.Result, Error: m.Error}, nil
}

// Call answers one request of the hub.
func (l *Link) Call(ctx context.Context, method string, params json.RawMessage, _ bridge.Notify) (Reply, error) {
	if method == "tools/call" {
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		json.Unmarshal(params, &p)
		switch p.Name {
		case ToolSend, ToolFetch:
			s, bad := l.files(ctx, p.Name, p.Arguments)
			b, _ := json.Marshal(text(s, bad))
			return Reply{Result: b}, nil
		}
	}
	r, err := l.post(ctx, method, params)
	var ne net.Error
	if err != nil && errors.As(err, &ne) && ctx.Err() == nil {
		l.fail(err)
	}
	return r, err
}

func pathsArg(a map[string]any) (out []string) {
	l, _ := a["paths"].([]any)
	for _, v := range l {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

const maxCopy = 10000

type moved struct {
	Path  string `json:"path"`
	As    string `json:"as,omitempty"`
	Bytes int64  `json:"bytes"`
}

func (l *Link) files(ctx context.Context, tool string, a map[string]any) (string, bool) {
	folder, err := l.local()
	if err != nil {
		return err.Error(), true
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "The project folder on this computer cannot be opened: " + err.Error(), true
	}
	defer root.Close()
	to, err := inside(strArg(a, "to"))
	if err != nil {
		return err.Error(), true
	}
	paths := pathsArg(a)
	if len(paths) == 0 {
		return "paths names no file", true
	}
	var done []moved
	var total int64
	for _, p := range paths {
		rel, err := inside(p)
		if err != nil {
			return err.Error(), true
		}
		var m []moved
		if tool == ToolSend {
			m, err = l.send(ctx, root, rel, to)
		} else {
			m, err = l.fetch(ctx, root, rel, to)
		}
		done = append(done, m...)
		for _, x := range m {
			total += x.Bytes
		}
		if err != nil {
			return asJSON(map[string]any{"error": err.Error(), "copied": done}), true
		}
	}
	return asJSON(map[string]any{"copied": done, "files": len(done), "bytes": total}), false
}

func (l *Link) send(ctx context.Context, root *os.Root, rel, to string) ([]moved, error) {
	var out []moved
	parent := path.Dir(filepath.ToSlash(rel))
	err := fs.WalkDir(root.FS(), filepath.ToSlash(rel), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if len(out) >= maxCopy {
			return fmt.Errorf("more than %d files; send fewer at a time", maxCopy)
		}
		name := p
		if parent != "." {
			name = strings.TrimPrefix(p, parent+"/")
		}
		dest := path.Join(filepath.ToSlash(to), name)
		f, err := root.Open(filepath.FromSlash(p))
		if err != nil {
			return err
		}
		defer f.Close()
		i, err := f.Stat()
		if err != nil {
			return err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPut, l.url("/files?path="+url.QueryEscape(dest)), f)
		req.ContentLength = i.Size()
		resp, err := l.c.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return refused(resp)
		}
		out = append(out, moved{Path: p, As: dest, Bytes: i.Size()})
		return nil
	})
	return out, err
}

func refused(resp *http.Response) error {
	var e struct{ Error string }
	json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&e)
	if e.Error == "" {
		e.Error = resp.Status
	}
	return errors.New(e.Error)
}

func (l *Link) fetch(ctx context.Context, root *os.Root, rel, to string) ([]moved, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, l.url("/list?path="+url.QueryEscape(filepath.ToSlash(rel))), nil)
	resp, err := l.c.Do(req)
	if err != nil {
		return nil, err
	}
	var listed struct {
		Entries []Entry `json:"entries"`
		Cut     bool    `json:"cut"`
		Error   string  `json:"error"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&listed)
	resp.Body.Close()
	files := []string{filepath.ToSlash(rel)} // a file lists as an error
	if resp.StatusCode == 200 {
		if listed.Cut {
			return nil, fmt.Errorf("%s holds more than %d files; fetch fewer at a time", rel, maxEntries)
		}
		files = files[:0]
		for _, e := range listed.Entries {
			if !e.Dir {
				files = append(files, e.Path)
			}
		}
	}
	parent := path.Dir(filepath.ToSlash(rel))
	var out []moved
	for _, p := range files {
		name := p
		if parent != "." {
			name = strings.TrimPrefix(p, parent+"/")
		}
		m, err := l.fetchOne(ctx, root, p, path.Join(filepath.ToSlash(to), name))
		if err != nil {
			return out, err
		}
		out = append(out, m)
	}
	return out, nil
}

// fetchOne writes beside a file that is there, never over it.
func (l *Link) fetchOne(ctx context.Context, root *os.Root, from, dest string) (moved, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, l.url("/files?path="+url.QueryEscape(from)), nil)
	resp, err := l.c.Do(req)
	if err != nil {
		return moved{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return moved{}, fmt.Errorf("%s: %w", from, refused(resp))
	}
	local := filepath.FromSlash(dest)
	if d := filepath.Dir(local); d != "." {
		if err := root.MkdirAll(d, 0o755); err != nil {
			return moved{}, err
		}
	}
	tmp := local + ".axonport-part"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return moved{}, err
	}
	n, err := io.Copy(f, resp.Body)
	if err == nil && resp.ContentLength >= 0 && n != resp.ContentLength {
		err = fmt.Errorf("%s: only %d of %d bytes came", from, n, resp.ContentLength)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		root.Remove(tmp)
		return moved{}, err
	}
	final := free(root, local)
	if err := root.Rename(tmp, final); err != nil {
		root.Remove(tmp)
		return moved{}, err
	}
	m := moved{Path: from, Bytes: n, As: filepath.ToSlash(final)}
	return m, nil
}

// free is the name, or one with a number added when that is taken.
func free(root *os.Root, name string) string {
	if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
		return name
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		n := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := root.Lstat(n); errors.Is(err, fs.ErrNotExist) {
			return n
		}
	}
}
