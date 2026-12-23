package admin

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"hub.local/internal/hub"
)

type desk struct{ shown int }

func (d *desk) ShowWindow()              { d.shown++ }
func (d *desk) OpenFolder(string) error  { return nil }
func (d *desk) LoginStart() (bool, bool) { return false, false }
func (d *desk) SetLoginStart(bool) error { return nil }
func (d *desk) Quit()                    {}

func TestWhoMayUseThePage(t *testing.T) {
	dir := t.TempDir()
	h, err := hub.New(hub.Options{DataDir: filepath.Join(dir, "d"), PluginsDir: filepath.Join(dir, "p")})
	if err != nil {
		t.Fatal(err)
	}
	d := &desk{}
	const addr = "127.0.0.1:9191"
	s := New(h, d, addr, fstest.MapFS{"index.html": {Data: []byte("page")}})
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
	if w := do("GET", "/", ""); w.Code != 200 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("page headers")
	}
	if do("POST", "/api/settings", `{"publicBase":"http://x.example"}`, "X-Session", id).Code != 400 {
		t.Error("a public address without https was accepted")
	}
}
