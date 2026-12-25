package admin

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"hub.local/internal/hub"
	"hub.local/internal/update"
)

type desk struct {
	shown    int
	shortcut []string
}

func (d *desk) OpenPage()               { d.shown++ }
func (d *desk) OpenFolder(string) error { return nil }
func (d *desk) Shortcut(name, plugin, icon string) error {
	d.shortcut = append(d.shortcut, name, plugin, icon)
	return nil
}
func (d *desk) PickFolder(string, string) (string, error) { return "", nil }
func (d *desk) LoginStart() (bool, bool)                  { return false, false }
func (d *desk) SetLoginStart(bool) error                  { return nil }
func (d *desk) Quit()                                     {}

func TestWhoMayUseThePage(t *testing.T) {
	dir := t.TempDir()
	h, err := hub.New(hub.Options{DataDir: filepath.Join(dir, "d"), PluginsDir: filepath.Join(dir, "p")})
	if err != nil {
		t.Fatal(err)
	}
	d := &desk{}
	const addr = "127.0.0.1:9191"
	s := New(h, d, addr, fstest.MapFS{"index.html": {Data: []byte("page")}})
	s.Update = update.New(update.Options{Version: "1.0.0", DataDir: t.TempDir()})
	do := func(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = addr
		for i := 0; i < len(hdr); i += 2 {
			if hdr[i] == "Host" {
				r.Host = hdr[i+1]
			} else {
				r.Header.Set(hdr[i], hdr[i+1])
			}
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	_, ticket, _ := strings.Cut(s.Ticket(), "#")
	redeem := func() *httptest.ResponseRecorder { return do("POST", "/api/session", `{"ticket":"`+ticket+`"}`) }
	w := redeem()
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	id := strings.Split(w.Body.String(), `"`)[3]
	if redeem().Code != http.StatusUnauthorized {
		t.Error("a ticket worked twice")
	}
	for _, c := range []struct {
		what string
		want int
		hdr  []string
	}{
		{"the page", 200, []string{"X-Session", id}},
		{"the page, with its origin", 200, []string{"X-Session", id, "Origin", "http://" + addr}},
		{"no session", 401, nil},
		{"a made-up session", 401, []string{"X-Session", "x"}},
		{"another site's script", 403, []string{"X-Session", id, "Origin", "https://evil.example"}},
		{"another local port's page", 403, []string{"X-Session", id, "Origin", "http://127.0.0.1:5199"}},
		{"a name pointed at this computer", 403, []string{"X-Session", id, "Host", "evil.example:9191"}},
		{"a tunnel", 403, []string{"X-Session", id, "Cf-Ray", "1"}},
	} {
		if got := do("GET", "/api/state", "", c.hdr...).Code; got != c.want {
			t.Errorf("%s: %d, want %d", c.what, got, c.want)
		}
	}
	if do("POST", "/api/show", "", "X-Key", "wrong").Code != 401 || do("POST", "/api/show", "", "X-Key", s.Key()).Code != 200 || d.shown != 1 {
		t.Error("show")
	}
	if do("POST", "/api/reopen", "").Code != 403 || do("POST", "/api/reopen", "", "Origin", "https://evil.example").Code != 403 || d.shown != 1 {
		t.Error("someone else could open the page")
	}
	for range 3 { // once, however often it is asked
		if w := do("POST", "/api/reopen", "", "Origin", "http://"+addr); w.Code != 200 || strings.Contains(w.Body.String(), "session") {
			t.Error("reopen", w.Code)
		}
	}
	if d.shown != 2 {
		t.Error("reopen", d.shown)
	}
	if w := do("GET", "/", ""); w.Code != 200 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("page headers")
	}
	if do("POST", "/api/settings", `{"publicBase":"http://x.example"}`, "X-Session", id).Code != 400 {
		t.Error("a public address without https was accepted")
	}
}

func TestUpload(t *testing.T) {
	dir := t.TempDir()
	h, err := hub.New(hub.Options{DataDir: filepath.Join(dir, "d"), PluginsDir: filepath.Join(dir, "p")})
	if err != nil {
		t.Fatal(err)
	}
	const addr = "127.0.0.1:9191"
	s := New(h, &desk{}, addr, fstest.MapFS{})
	id := s.redeem(strings.SplitN(s.Ticket(), "#", 2)[1])
	manifest := `{"schema":1,"id":"a","name":"A","version":"1","transport":"stdio","run":{"command":"no-such-program"}}`
	form := func(files ...string) (string, *bytes.Buffer) {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		for i := 0; i < len(files); i += 2 {
			w, _ := m.CreateFormFile(files[i], "x")
			w.Write([]byte(files[i+1]))
		}
		m.Close()
		return m.FormDataContentType(), &b
	}
	put := func(session, kind, ctype string, body io.Reader) (int, map[string]any) {
		r := httptest.NewRequest("PUT", "/api/install/"+kind, body)
		r.Host = addr
		r.Header.Set("Content-Type", ctype)
		r.Header.Set("X-Session", session)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		out := map[string]any{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	ct, b := form("my-folder/plugin.json", manifest, "my-folder/lib/x.py", "x")
	if code, _ := put("", "folder", ct, bytes.NewReader(b.Bytes())); code != 401 {
		t.Fatal("no session:", code)
	}
	code, v := put(id, "folder", ct, b)
	if code != 200 || v["id"] != "a" || v["files"] != 2.0 {
		t.Fatal(code, v)
	}
	ct, b = form("../../x", "x", "my-folder/plugin.json", manifest)
	if code, v := put(id, "folder", ct, b); code != 400 || v["say"] == nil {
		t.Fatal(code, v)
	}
	if code, v := put(id, "zip", "application/zip", strings.NewReader("no")); code != 400 || v["say"] == nil {
		t.Fatal(code, v)
	}
	if h.Has("a") {
		t.Fatal("in place before anyone agreed")
	}
}
