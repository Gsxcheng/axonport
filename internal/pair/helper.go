package pair

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Asking is a main computer that knows the code and waits for the user's yes.
type Asking struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	System string `json:"system"`
	From   string `json:"from"` // its address
	fp     string
	answer chan bool
}

// Window is the time in which a main computer may pair with this one.
type Window struct {
	Code   string    `json:"code"`
	Until  time.Time `json:"until"`
	Tries  int       `json:"tries"`
	Asking *Asking   `json:"asking,omitempty"`
}

const (
	codeFor  = 5 * time.Minute
	maxTries = 3
	yesFor   = 2 * time.Minute
)

// Helper serves the computers that use this one.
type Helper struct {
	Self    *Self
	Book    *Book
	Name    string // of this computer
	Version string
	Jobs    *Jobs
	Log     func(string)
	// Asked tells that a main computer waits for a yes, and Changed that
	// something the page shows changed.
	Asked   func(Asking)
	Changed func()
	// About adds what is known about this computer, such as its graphics.
	About func() map[string]any

	mu     sync.Mutex
	win    *Window
	srv    *http.Server
	addr   string
	active map[string]time.Time // main computers, when they last asked
}

func (h *Helper) changed() {
	if h.Changed != nil {
		h.Changed()
	}
}

func (h *Helper) log(s string) {
	if h.Log != nil {
		h.Log(s)
	}
}

// Listen starts serving on the port, on every network of this computer, but
// only to those that are near.
func (h *Helper) Listen(port int) error {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return err
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{h.Self.Cert}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS13}
	srv := &http.Server{Handler: h.handler(), ReadHeaderTimeout: 15 * time.Second, TLSConfig: cfg,
		ErrorLog: nil}
	h.mu.Lock()
	h.srv, h.addr = srv, l.Addr().String()
	h.active = map[string]time.Time{}
	h.mu.Unlock()
	go srv.ServeTLS(listener{l}, "", "")
	h.log("helper: listening on " + l.Addr().String())
	return nil
}

// Close ends serving and every job.
func (h *Helper) Close() {
	h.mu.Lock()
	srv := h.srv
	h.srv, h.win = nil, nil
	h.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
	if h.Jobs != nil {
		h.Jobs.StopAll()
	}
}

func (h *Helper) Serving() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.srv != nil }

// Open shows a new code for a while.
func (h *Helper) Open() Window {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.win != nil && h.win.Asking != nil {
		h.win.Asking.answer <- false
	}
	h.win = &Window{Code: NewCode(), Until: time.Now().Add(codeFor)}
	return *h.win
}

// Shut takes the code away.
func (h *Helper) Shut() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.win != nil && h.win.Asking != nil {
		select {
		case h.win.Asking.answer <- false:
		default:
		}
	}
	h.win = nil
}

// Code is the code as it is now, if there is one.
func (h *Helper) Code() *Window {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.win == nil || time.Now().After(h.win.Until) && h.win.Asking == nil {
		h.win = nil
		return nil
	}
	w := *h.win
	if w.Asking != nil {
		a := *w.Asking
		w.Asking = &a
	}
	return &w
}

// Answer is the user's yes or no to a main computer that asks.
func (h *Helper) Answer(id string, yes bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.win == nil || h.win.Asking == nil || h.win.Asking.ID != id {
		return errors.New("no computer waits for an answer")
	}
	select {
	case h.win.Asking.answer <- yes:
	default:
	}
	return nil
}

// Active is the main computers that asked something lately.
func (h *Helper) Active() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for name, t := range h.active {
		if time.Since(t) < 2*time.Minute {
			out = append(out, name)
		}
	}
	return out
}

func fpOf(r *http.Request) string {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return ""
	}
	return Fingerprint(r.TLS.PeerCertificates[0].Raw)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type pairRequest struct {
	Name   string `json:"name"`
	System string `json:"system"`
	Proof  string `json:"proof"`
}

type pairReply struct {
	Name   string `json:"name"`
	System string `json:"system"`
	Shell  string `json:"shell"`
	Proof  string `json:"proof"`
	Error  string `json:"error,omitempty"`
}

func clip(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (h *Helper) pair(w http.ResponseWriter, r *http.Request) {
	var q pairRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&q); err != nil {
		writeJSON(w, 400, pairReply{Error: "bad request"})
		return
	}
	main, me := fpOf(r), h.Self.FP
	h.mu.Lock()
	win := h.win
	if win == nil || time.Now().After(win.Until) || win.Asking != nil {
		h.mu.Unlock()
		writeJSON(w, 403, pairReply{Error: "closed"})
		return
	}
	if !fits(q.Proof, proof(win.Code, "main", main, me)) {
		win.Tries++
		if win.Tries >= maxTries {
			h.win = nil
		}
		h.mu.Unlock()
		h.log("helper: a wrong pairing code from " + r.RemoteAddr)
		h.changed()
		writeJSON(w, 403, pairReply{Error: "code"})
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	a := &Asking{ID: Short(main), Name: clip(q.Name, 60), System: clip(q.System, 20), From: host, fp: main, answer: make(chan bool, 1)}
	win.Asking = a
	code := win.Code
	h.mu.Unlock()
	h.changed()
	if h.Asked != nil {
		h.Asked(*a)
	}
	var yes bool
	select {
	case yes = <-a.answer:
	case <-time.After(yesFor):
	case <-r.Context().Done():
	}
	h.mu.Lock()
	if h.win == win {
		h.win = nil // a code is used once
	}
	h.mu.Unlock()
	defer h.changed()
	if !yes {
		writeJSON(w, 403, pairReply{Error: "refused"})
		return
	}
	if err := h.Book.AddMain(Peer{ID: a.ID, Name: a.Name, FP: main, System: a.System, Since: time.Now()}); err != nil {
		writeJSON(w, 500, pairReply{Error: err.Error()})
		return
	}
	h.log("helper: paired with " + a.Name)
	writeJSON(w, 200, pairReply{Name: h.Name, System: System(), Shell: Shells()[0], Proof: proof(code, "helper", me, main)})
}

// System names this one as the other computer is told.
func System() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

func (h *Helper) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pair", h.pair)
	known := func(f func(w http.ResponseWriter, r *http.Request, from Peer)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, ok := h.Book.mainByFP(fpOf(r))
			if !ok {
				writeJSON(w, 401, map[string]string{"error": "not paired"})
				return
			}
			h.mu.Lock()
			if h.active != nil {
				h.active[p.Name] = time.Now()
			}
			h.mu.Unlock()
			f(w, r, p)
		}
	}
	mux.HandleFunc("POST /mcp", known(h.mcp))
	mux.HandleFunc("DELETE /mcp", known(func(w http.ResponseWriter, _ *http.Request, _ Peer) { w.WriteHeader(204) }))
	mux.HandleFunc("PUT /files", known(h.putFile))
	mux.HandleFunc("GET /files", known(h.getFile))
	mux.HandleFunc("GET /list", known(h.listFiles))
	mux.HandleFunc("POST /forget", known(func(w http.ResponseWriter, _ *http.Request, p Peer) {
		h.Book.Forget(p.ID)
		h.log("helper: " + p.Name + " cut the pairing")
		h.changed()
		w.WriteHeader(204)
	}))
	return mux
}

func (h *Helper) root() (*os.Root, error) {
	f := h.Book.Helper().Folder
	if f == "" {
		return nil, errors.New("no work folder is chosen on that computer")
	}
	return os.OpenRoot(f)
}

const maxFile = 64 << 30

func (h *Helper) putFile(w http.ResponseWriter, r *http.Request, from Peer) {
	rel, err := inside(r.URL.Query().Get("path"))
	if err == nil && rel == "." {
		err = errors.New("no file name")
	}
	root, e := h.root()
	if err == nil {
		err = e
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	defer root.Close()
	if d := filepath.Dir(rel); d != "." {
		if err := root.MkdirAll(d, 0o755); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	tmp := rel + ".axonport-part"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, maxFile))
	if err == nil && r.ContentLength >= 0 && n != r.ContentLength {
		err = fmt.Errorf("only %d of %d bytes came", n, r.ContentLength)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		root.Remove(tmp)
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	h.log(fmt.Sprintf("helper: %s sent %s (%d bytes)", from.Name, rel, n))
	writeJSON(w, 200, map[string]any{"bytes": n})
}

func (h *Helper) getFile(w http.ResponseWriter, r *http.Request, _ Peer) {
	rel, err := inside(r.URL.Query().Get("path"))
	root, e := h.root()
	if err == nil {
		err = e
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil || i.IsDir() {
		writeJSON(w, 400, map[string]string{"error": rel + " is a folder"})
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(i.Size(), 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, f)
}

// Entry is a file or folder in the work folder.
type Entry struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Dir      bool      `json:"dir,omitempty"`
	Modified time.Time `json:"modified"`
}

const maxEntries = 2000

// list walks a folder under root.
func list(root *os.Root, rel string) ([]Entry, bool, error) {
	var out []Entry
	cut := false
	err := fs.WalkDir(root.FS(), filepath.ToSlash(rel), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == filepath.ToSlash(rel) && d.IsDir() {
			return nil
		}
		if strings.HasSuffix(p, ".axonport-part") {
			return nil
		}
		if len(out) >= maxEntries {
			cut = true
			return fs.SkipAll
		}
		i, err := d.Info()
		if err != nil {
			return nil
		}
		e := Entry{Path: p, Dir: d.IsDir(), Modified: i.ModTime().Truncate(time.Second)}
		if !d.IsDir() {
			e.Size = i.Size()
		}
		out = append(out, e)
		return nil
	})
	return out, cut, err
}

func (h *Helper) listFiles(w http.ResponseWriter, r *http.Request, _ Peer) {
	rel, err := inside(r.URL.Query().Get("path"))
	root, e := h.root()
	if err == nil {
		err = e
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	defer root.Close()
	out, cut, err := list(root, rel)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"entries": out, "cut": cut})
}

var _ = context.Background
