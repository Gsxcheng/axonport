// Package admin serves the management page to the user's own browser. It only ever listens on this
// computer, on a port of its own, and is never reachable through the MCP port.
package admin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"hub.local/internal/brand"
	"hub.local/internal/dial"
	"hub.local/internal/fetch"
	"hub.local/internal/hub"
	"hub.local/internal/plugin"
	"hub.local/internal/update"
)

// Desktop is what the page can ask of the system it runs on.
type Desktop interface {
	OpenPage() // in the user's browser, with a new ticket
	OpenFolder(dir string) error
	PickFolder(title, start string) (string, error) // nothing when the user picks none
	// Shortcut puts one on the desktop that opens a plugin's program in its
	// project folder, with the icon of that program.
	Shortcut(name, plugin, icon string) error
	// LoginStart reports whether the program starts at login, and whether it can.
	LoginStart() (on, can bool)
	SetLoginStart(on bool) error
	Quit()
}

type Server struct {
	hub     *hub.Hub
	desk    Desktop
	addr    string
	key     string // lets a second start of the program ask this one for its page
	mu      sync.Mutex
	tickets map[string]time.Time
	session map[string]time.Time // when it was last used
	seen    time.Time            // last sign of an open page
	opened  time.Time            // the last time someone without a session asked for the page
	pages   http.Handler
	Update  *update.Updater // of this program; set before Handler is used
}

func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func New(h *hub.Hub, d Desktop, addr string, web fs.FS) *Server {
	return &Server{hub: h, desk: d, addr: addr, key: random(), tickets: map[string]time.Time{},
		session: map[string]time.Time{}, pages: http.FileServerFS(web)}
}

func (s *Server) Key() string { return s.key }

// Watched says whether a page is open and looking.
func (s *Server) Watched() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.seen) < 5*time.Second
}

// Ticket makes an address that opens the page once, within a few minutes. The
// ticket is after the #, so the browser never sends it as part of the address.
func (s *Server) Ticket() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := random()
	s.tickets[t] = time.Now().Add(5 * time.Minute)
	return "http://" + s.addr + "/#" + t
}

// Sessions is for the next version of this program, so that open pages go on.
func (s *Server) Sessions() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.session)
}

func (s *Server) Resume(sessions map[string]time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.Copy(s.session, sessions)
}

func (s *Server) redeem(t string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.tickets[t]
	delete(s.tickets, t)
	if !ok || time.Now().After(until) {
		return ""
	}
	for id, used := range s.session {
		if time.Since(used) > sessionFor {
			delete(s.session, id)
		}
	}
	id := random()
	s.session[id] = time.Now()
	return id
}

// A session is kept by the browser for this address, so that a reload, another
// tab or a bookmark works. It ends when this program does, or when it was not
// used for a while.
const sessionFor = 7 * 24 * time.Hour

func (s *Server) valid(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	used, ok := s.session[id]
	if !ok || time.Since(used) > sessionFor {
		delete(s.session, id)
		return false
	}
	s.session[id] = time.Now()
	s.seen = time.Now()
	return true
}

// reopen lets a page without a session ask for a new one. The asker gets
// nothing: the page opens in the browser of the user at this computer.
func (s *Server) reopen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.opened) < 3*time.Second {
		return false
	}
	s.opened = time.Now()
	return true
}

// local refuses anything that did not come from the page itself: a name that
// was pointed at this computer, another site's script, or a tunnel.
func (s *Server) local(r *http.Request) bool {
	_, port, _ := net.SplitHostPort(s.addr)
	host, p, err := net.SplitHostPort(r.Host)
	if err != nil || p != port || (host != "127.0.0.1" && host != "localhost") {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || u.Scheme != "http" || u.Host != r.Host {
			return false
		}
	}
	for _, h := range []string{"Cf-Ray", "Cf-Connecting-Ip", "X-Forwarded-For", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type request struct {
	Digest     string            `json:"digest"`
	On         bool              `json:"on"`
	Values     map[string]string `json:"values"`
	PublicBase string            `json:"publicBase"`
	RootPlugin string            `json:"rootPlugin"`
	Which      string            `json:"which"`
	Ticket     string            `json:"ticket"`
	Tool       string            `json:"tool"`
	Level      plugin.Level      `json:"level"`
	Answer     string            `json:"answer"`
	Kind       string            `json:"kind"`
	Text       string            `json:"text"`
	Name       string            `json:"name"`
	ID         string            `json:"id"`
	URL        string            `json:"url"`
	Path       string            `json:"path"`
	Network    dial.Settings     `json:"network"`
	Icons      []string          `json:"icons"`
}

type call func(r *http.Request, q request) (any, error)

// Launch opens a plugin's program in its project folder, and the page when that
// does not work, because it says why.
func (s *Server) Launch(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := s.hub.Launch(ctx, id); err != nil {
		s.hub.Log.Print(id + ": from the shortcut: " + err.Error())
		s.desk.OpenPage()
	}
}

func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	on := func(pattern string, f call) {
		api.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			var q request
			if r.Method == http.MethodPost {
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
					reply(w, 400, map[string]string{"error": "bad request: " + err.Error()})
					return
				}
			}
			v, err := f(r, q)
			var ask *hub.NeedsApproval
			var problem *plugin.Problem
			switch {
			case errors.As(err, &problem):
				reply(w, 400, map[string]any{"error": err.Error(), "say": problem.Say})
			case errors.As(err, &ask):
				reply(w, http.StatusConflict, map[string]any{"approve": ask})
			case err != nil:
				reply(w, 400, map[string]string{"error": err.Error()})
			case v == nil:
				reply(w, 200, map[string]bool{"ok": true})
			default:
				reply(w, 200, v)
			}
		})
	}
	h := s.hub
	on("GET /api/state", func(*http.Request, request) (any, error) {
		on, can := s.desk.LoginStart()
		return struct {
			hub.StateView
			LoginStart    bool        `json:"loginStart"`
			CanLoginStart bool        `json:"canLoginStart"`
			Update        update.View `json:"update"`
		}{h.View(), on, can, s.Update.View()}, nil
	})
	on("POST /api/update/check", func(r *http.Request, q request) (any, error) {
		var found int
		var failed []string
		if q.Which != "program" {
			found, failed = h.CheckPlugins(r.Context())
		}
		s.Update.Check(r.Context(), true) // what went wrong is in the state
		return map[string]any{"plugins": found, "failed": failed}, nil
	})
	on("POST /api/update/install", func(_ *http.Request, q request) (any, error) {
		if !q.On && !h.Idle(0) {
			return map[string]bool{"busy": true}, nil
		}
		go s.Update.Install(context.Background())
		return nil, nil
	})
	on("POST /api/update/mode", func(_ *http.Request, q request) (any, error) { return nil, s.Update.SetMode(update.Mode(q.Which)) })
	on("POST /api/update/seen", func(*http.Request, request) (any, error) { return nil, s.Update.Seen() })
	on("POST /api/network", func(_ *http.Request, q request) (any, error) { return nil, h.Store().SetNetwork(q.Network) })
	on("GET /api/logs/{id}", func(r *http.Request, _ request) (any, error) { return h.Logs(r.PathValue("id")) })
	on("POST /api/rescan", func(*http.Request, request) (any, error) { h.Rescan(); return nil, nil })
	// Adding a plugin has two steps: one that shows what would run, and Install
	// with the digest of what was shown.
	on("POST /api/install/text", func(_ *http.Request, q request) (any, error) { return some(h.PrepareText(q.Text, q.Name, q.ID)) })
	on("POST /api/install/git", func(r *http.Request, q request) (any, error) { return some(h.PrepareGit(r.Context(), q.URL)) })
	on("POST /api/install/builtin", func(_ *http.Request, q request) (any, error) { return some(h.PrepareBuiltin(q.ID)) })
	on("GET /api/market", func(r *http.Request, _ request) (any, error) {
		// What is here at once; with "look" or "now" after asking for the latest.
		if q := r.URL.Query(); q.Has("look") || q.Has("now") {
			h.RefreshMarket(r.Context(), q.Has("now"))
		}
		return h.Market(), nil
	})
	on("POST /api/install/market", func(r *http.Request, q request) (any, error) { return some(h.PrepareMarket(r.Context(), q.ID)) })
	on("GET /api/discover", func(r *http.Request, _ request) (any, error) {
		q := r.URL.Query()
		most, _ := strconv.Atoi(q.Get("most"))
		return h.Discover(r.Context(), hub.Find{Asked: q.Get("q"), Shelf: q.Get("shelf"), From: q.Get("from"), Sort: q.Get("sort"), Most: most, Here: q.Has("here")}), nil
	})
	on("POST /api/features", func(_ *http.Request, q request) (any, error) { return nil, h.SetFeature(q.Which, q.On) })
	on("POST /api/install/quick", func(r *http.Request, q request) (any, error) { return some(h.PrepareQuick(r.Context(), q.Text)) })
	on("POST /api/install/catalogue", func(r *http.Request, q request) (any, error) {
		return some(h.PrepareCatalogue(r.Context(), q.ID))
	})
	on("GET /api/plugins/{id}/command", func(r *http.Request, _ request) (any, error) {
		t, err := h.Command(r.PathValue("id"))
		return map[string]string{"text": t}, err
	})
	on("POST /api/plugins/{id}/update", func(r *http.Request, _ request) (any, error) {
		return some(h.PrepareUpdate(r.Context(), r.PathValue("id")))
	})
	on("PUT /api/install/{kind}", func(r *http.Request, _ request) (any, error) { return some(upload(h, r)) })
	on("POST /api/stages/{stage}/choose", func(r *http.Request, q request) (any, error) {
		return some(h.Choose(r.PathValue("stage"), q.Path))
	})
	on("POST /api/stages/{stage}/install", func(r *http.Request, q request) (any, error) {
		id, err := h.Install(r.PathValue("stage"), q.Digest, q.Values)
		return map[string]string{"id": id}, err
	})
	on("POST /api/stages/{stage}/discard", func(r *http.Request, _ request) (any, error) { return nil, h.Discard(r.PathValue("stage")) })
	on("POST /api/plugins/{id}/start", func(r *http.Request, q request) (any, error) {
		return nil, h.Start(r.PathValue("id"), q.Digest)
	})
	on("POST /api/plugins/{id}/stop", func(r *http.Request, _ request) (any, error) { return nil, h.Stop(r.PathValue("id")) })
	on("POST /api/plugins/{id}/restart", func(r *http.Request, q request) (any, error) {
		if err := h.Stop(r.PathValue("id")); err != nil {
			return nil, err
		}
		return nil, h.Start(r.PathValue("id"), q.Digest)
	})
	on("POST /api/plugins/{id}/test", func(r *http.Request, _ request) (any, error) {
		n, err := h.Test(r.Context(), r.PathValue("id"))
		return map[string]int{"tools": n}, err
	})
	token := func(get func(string) (string, error)) call {
		return func(r *http.Request, _ request) (any, error) {
			if !h.Has(r.PathValue("id")) {
				return nil, errors.New("no such plugin")
			}
			t, err := get(r.PathValue("id"))
			return map[string]string{"token": t}, err
		}
	}
	on("POST /api/plugins/{id}/token", token(h.Store().Token))
	on("POST /api/plugins/{id}/reset-token", token(h.Store().ResetToken))
	on("POST /api/plugins/{id}/connections", func(r *http.Request, q request) (any, error) {
		c, t, err := h.Connect(r.PathValue("id"), q.Name)
		return map[string]string{"id": c.ID, "token": t}, err
	})
	on("POST /api/plugins/{id}/connections/{conn}/token", func(r *http.Request, _ request) (any, error) {
		t, err := h.Store().ConnToken(r.PathValue("id"), r.PathValue("conn"))
		return map[string]string{"token": t}, err
	})
	on("POST /api/plugins/{id}/connections/{conn}/hand", func(r *http.Request, q request) (any, error) {
		return nil, h.HandOver(r.PathValue("id"), r.PathValue("conn"), q.On)
	})
	on("POST /api/plugins/{id}/connections/{conn}/remove", func(r *http.Request, _ request) (any, error) {
		return nil, h.Disconnect(r.PathValue("id"), r.PathValue("conn"))
	})
	// Answers at once, with what is here, and says whether to ask again.
	on("POST /api/icons", func(_ *http.Request, q request) (any, error) {
		got, more := h.Icons(q.Icons)
		return map[string]any{"icons": got, "more": more}, nil
	})
	on("GET /api/ais", func(*http.Request, request) (any, error) { return h.AIs(), nil })
	on("POST /api/ais", func(_ *http.Request, q request) (any, error) {
		id, text, err := h.NewAI(q.Name)
		return map[string]string{"id": id, "text": text}, err
	})
	on("GET /api/ais/{ai}/plan", func(r *http.Request, _ request) (any, error) {
		p, err := h.PlanAI(r.PathValue("ai"))
		if err != nil {
			return nil, err
		}
		return p, nil
	})
	on("GET /api/ais/{ai}/text", func(r *http.Request, _ request) (any, error) {
		t, err := h.PasteAI(r.PathValue("ai"))
		return map[string]string{"text": t}, err
	})
	on("POST /api/ais/{ai}/connect", func(r *http.Request, _ request) (any, error) {
		file, err := h.ConnectAI(r.PathValue("ai"))
		if err == nil && file != "" {
			err = s.desk.OpenFolder(file) // with the program that installs it
		}
		return nil, err
	})
	on("POST /api/ais/{ai}/disconnect", func(r *http.Request, _ request) (any, error) { return nil, h.DisconnectAI(r.PathValue("ai")) })
	on("POST /api/welcomed", func(*http.Request, request) (any, error) { return nil, h.Store().Welcomed() })
	on("POST /api/plugins/{id}/settings", func(r *http.Request, q request) (any, error) {
		return nil, h.SetSettings(r.PathValue("id"), q.Values)
	})
	on("POST /api/plugins/{id}/access", func(r *http.Request, q request) (any, error) {
		return nil, h.SetAccess(r.PathValue("id"), q.Tool, q.Level)
	})
	on("POST /api/plugins/{id}/forget", func(r *http.Request, q request) (any, error) {
		return nil, h.Forget(r.PathValue("id"), q.Tool, q.Kind)
	})
	on("POST /api/asks/{ask}", func(r *http.Request, q request) (any, error) {
		return nil, h.Answer(r.PathValue("ask"), q.Answer)
	})
	on("GET /api/calls", func(*http.Request, request) (any, error) { return h.Calls(), nil })
	on("GET /api/calls/{call}", func(r *http.Request, _ request) (any, error) {
		t, err := h.CallArgs(r.PathValue("call"))
		return map[string]string{"text": t}, err
	})
	on("POST /api/plugins/{id}/project", func(r *http.Request, q request) (any, error) {
		return nil, h.SetProject(r.PathValue("id"), q.Path)
	})
	on("POST /api/plugins/{id}/project/pick", func(_ *http.Request, q request) (any, error) {
		dir, err := s.desk.PickFolder(q.Text, q.Path)
		return map[string]string{"path": dir}, err
	})
	on("POST /api/plugins/{id}/project/open", func(r *http.Request, q request) (any, error) {
		return nil, h.OpenProject(r.PathValue("id"), q.Path)
	})
	on("POST /api/plugins/{id}/project/program", func(r *http.Request, q request) (any, error) {
		return nil, h.SetProgram(r.PathValue("id"), q.Path)
	})
	on("POST /api/plugins/{id}/project/move", func(r *http.Request, _ request) (any, error) { return nil, h.MoveIn(r.PathValue("id")) })
	on("POST /api/plugins/{id}/project/stop", func(r *http.Request, _ request) (any, error) { h.StopMove(r.PathValue("id")); return nil, nil })
	on("POST /api/plugins/{id}/project/quiet", func(r *http.Request, q request) (any, error) { return nil, h.SetQuiet(r.PathValue("id"), q.On) })
	on("POST /api/plugins/{id}/project/shut", func(r *http.Request, q request) (any, error) { return nil, h.ShutSeen(r.PathValue("id"), q.On) })
	on("POST /api/plugins/{id}/project/shortcut", func(r *http.Request, q request) (any, error) {
		v := h.Project(r.PathValue("id"))
		if v == nil || v.Folder == "" {
			return nil, errors.New("no project folder")
		}
		return nil, s.desk.Shortcut(q.Name, r.PathValue("id"), v.Blender)
	})
	on("POST /api/plugins/{id}/project/bin", func(r *http.Request, _ request) (any, error) {
		d, err := h.ShowBin(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return nil, s.desk.OpenFolder(d)
	})
	on("POST /api/copies/clear", func(*http.Request, request) (any, error) { return nil, h.ClearCopies() })
	on("POST /api/plugins/{id}/project/show", func(r *http.Request, _ request) (any, error) {
		p := h.Store().Plugin(r.PathValue("id")).Project
		if p == nil {
			return nil, errors.New("no project folder")
		}
		return nil, s.desk.OpenFolder(p.Folder)
	})
	on("POST /api/plugins/{id}/remove", func(r *http.Request, _ request) (any, error) { return nil, h.Remove(r.PathValue("id")) })
	on("POST /api/settings", func(_ *http.Request, q request) (any, error) {
		base := strings.TrimRight(strings.TrimSpace(q.PublicBase), "/")
		if base != "" {
			u, err := url.Parse(base)
			if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || u.User != nil {
				return nil, errors.New("the public address must look like https://name.example.com")
			}
		}
		if q.RootPlugin != "" && !h.Has(q.RootPlugin) {
			return nil, errors.New("no such plugin")
		}
		return nil, h.Store().SetGlobal(base, q.RootPlugin)
	})
	on("POST /api/login-start", func(_ *http.Request, q request) (any, error) { return nil, s.desk.SetLoginStart(q.On) })
	on("POST /api/open-folder", func(_ *http.Request, q request) (any, error) {
		v := h.View()
		if q.Which == "data" {
			return nil, s.desk.OpenFolder(v.DataDir)
		}
		return nil, s.desk.OpenFolder(v.PluginsDir)
	})
	// Another computer of the user's.
	on("GET /api/pair", func(*http.Request, request) (any, error) { return h.Pairing(), nil })
	on("POST /api/pair/helper", func(_ *http.Request, q request) (any, error) { return nil, h.SetHelper(q.On, q.Path) })
	on("POST /api/pair/code", func(_ *http.Request, q request) (any, error) { return h.HelperCode(q.On) })
	on("POST /api/pair/answer", func(_ *http.Request, q request) (any, error) { return nil, h.AnswerPairing(q.ID, q.Answer == "yes") })
	on("POST /api/pair/stop", func(_ *http.Request, q request) (any, error) {
		if q.ID != "" {
			return nil, h.StopJob(q.ID)
		}
		return map[string]int{"stopped": h.StopJobs()}, nil
	})
	on("GET /api/pair/jobs/{id}", func(r *http.Request, _ request) (any, error) {
		t, err := h.JobOutput(r.PathValue("id"))
		return map[string]string{"text": t}, err
	})
	on("POST /api/pair/with", func(r *http.Request, q request) (any, error) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute) // the user says yes over there
		defer cancel()
		id, err := h.PairWith(ctx, q.URL, q.Text, q.Path)
		return map[string]string{"id": id}, err
	})
	on("POST /api/pair/local", func(_ *http.Request, q request) (any, error) { return nil, h.SetHelperFolder(q.ID, q.Path) })
	on("POST /api/pair/forget", func(r *http.Request, q request) (any, error) { return nil, h.Unpair(r.Context(), q.ID) })
	on("POST /api/pair/pick", func(_ *http.Request, q request) (any, error) {
		dir, err := s.desk.PickFolder(q.Name, q.Path)
		return map[string]string{"path": dir}, err
	})
	on("POST /api/quit", func(*http.Request, request) (any, error) {
		time.AfterFunc(300*time.Millisecond, s.desk.Quit)
		return nil, nil
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cache-Control", "no-store")
		if !s.local(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == "/api/hello" && r.Method == http.MethodGet: // for a second start of the program
			reply(w, 200, map[string]string{"app": brand.ID, "name": brand.Name})
		case r.URL.Path == "/api/show" && r.Method == http.MethodPost:
			if !same(r.Header.Get("X-Key"), s.key) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if id := r.URL.Query().Get("project"); id != "" {
				go s.Launch(id)
			} else {
				s.desk.OpenPage()
			}
			reply(w, 200, map[string]bool{"ok": true})
		case r.URL.Path == "/api/reopen" && r.Method == http.MethodPost:
			// Only from the page itself, which local has checked when there is an origin.
			if r.Header.Get("Origin") == "" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if s.reopen() {
				s.desk.OpenPage()
			}
			reply(w, 200, map[string]bool{"ok": true})
		case r.URL.Path == "/api/session" && r.Method == http.MethodPost:
			var q request
			json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q)
			if id := s.redeem(q.Ticket); id != "" {
				reply(w, 200, map[string]string{"session": id})
				return
			}
			reply(w, http.StatusUnauthorized, map[string]string{"error": "session"})
		case strings.HasPrefix(r.URL.Path, "/api/pair") && r.Header.Get("X-Key") != "":
			// From the terminal on this computer, which can read the key file.
			if !same(r.Header.Get("X-Key"), s.key) || r.Header.Get("Origin") != "" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			api.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/"):
			// The session goes in a header and not in a cookie: cookies are
			// shared by every port of 127.0.0.1.
			if !s.valid(r.Header.Get("X-Session")) {
				reply(w, http.StatusUnauthorized, map[string]string{"error": "session"})
				return
			}
			api.ServeHTTP(w, r)
		case r.Method == http.MethodGet:
			s.pages.ServeHTTP(w, r)
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	})
}

// some keeps a nil pointer from looking like an answer.
func some(v *hub.Preview, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return v, nil
}

const maxUpload = 210 << 20

// upload takes a zip as the body, or the files of a folder as a form whose
// field names are their paths.
func upload(h *hub.Hub, r *http.Request) (*hub.Preview, error) {
	body := http.MaxBytesReader(nil, r.Body, maxUpload)
	defer body.Close()
	switch kind := r.PathValue("kind"); kind {
	case "zip":
		tmp, err := os.CreateTemp("", "plugin-*.zip")
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		n, err := io.Copy(tmp, body)
		if err != nil {
			return nil, tooBig(err)
		}
		return h.PrepareFiles(kind, func(f *fetch.Folder) error { _, err := f.Zip(tmp, n); return err })
	case "folder":
		r.Body = body
		m, err := r.MultipartReader()
		if err != nil {
			return nil, err
		}
		return h.PrepareFiles(kind, func(f *fetch.Folder) error {
			for {
				p, err := m.NextPart()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return tooBig(err)
				}
				if err := f.Add(p.FormName(), p); err != nil {
					return tooBig(err)
				}
			}
		})
	}
	return nil, errors.New("no such kind")
}

func tooBig(err error) error {
	var m *http.MaxBytesError
	if errors.As(err, &m) {
		return plugin.NewProblem("文件太大了。", "This is too large.")
	}
	return err
}
