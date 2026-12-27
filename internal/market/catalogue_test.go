package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// registry stands in for the MCP Registry, a page of two at a time.
func registry(t *testing.T, servers []string, status map[int]string) *int {
	stumbles := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != "/v0.1/servers" || q.URL.Query().Get("version") != "latest" {
			http.NotFound(w, q)
			return
		}
		if stumbles++; stumbles == 2 { // once in a while it does
			http.Error(w, "busy", 503)
			return
		}
		from := 0
		fmt.Sscan(q.URL.Query().Get("cursor"), &from)
		var out []json.RawMessage
		for i := from; i < min(from+2, len(servers)); i++ {
			st := status[i]
			if st == "" {
				st = "active"
			}
			out = append(out, json.RawMessage(fmt.Sprintf(`{"server":%s,"_meta":{"io.modelcontextprotocol.registry/official":{"status":%q,"updatedAt":"2026-12-0%dT10:00:00Z"}}}`, servers[i], st, i%9+1)))
		}
		next := ""
		if from+2 < len(servers) {
			next = fmt.Sprint(from + 2)
		}
		json.NewEncoder(w).Encode(map[string]any{"servers": out, "metadata": map[string]any{"nextCursor": next}})
	}))
	was, rest := Registry, pause
	Registry, pause = s.URL, time.Millisecond
	t.Cleanup(func() { s.Close(); Registry, pause = was, rest })
	return &stumbles
}

func server(name, about, kind, pack string) string {
	return fmt.Sprintf(`{"name":%q,"description":%q,"repository":{"url":"https://github.com/%s"},"packages":[{"registryType":%q,"identifier":%q,"version":"1.0.0","transport":{"type":"stdio"}}]}`,
		name, about, strings.TrimPrefix(name, "io.github."), kind, pack)
}

func names(l []Entry) string {
	var out []string
	for _, e := range l {
		out = append(out, e.Name)
	}
	return strings.Join(out, " ")
}

func TestCollect(t *testing.T) { // not parallel: it replaces addresses
	registry(t, []string{
		server("io.github.zoe/blender-mcp", "Draws", "npm", "zoe-blender"),
		server("io.github.ann/paint", "Paints in\u202e Blender\nand more", "pypi", "paint-mcp"),
		server("io.github.bad/blender", "Blender", "npm", "bad"),
		server("io.github.old/blender", "Blender", "npm", "old"),
		`{"name":"com.example/far","description":"Blender","remotes":[{"type":"sse","url":"https://a.example"}]}`,
		`{"name":7}`,
	}, map[int]string{3: "deleted"})
	c, err := Collect(t.Context(), "", []Withdrawn{{Repo: "Bad/blender"}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if names(c.Servers) != "io.github.ann/paint io.github.zoe/blender-mcp" {
		t.Fatal(names(c.Servers))
	}
	if e := c.Servers[0]; e.Plugin.Description[""] != "Paints in Blender and more" || e.Kind != "pypi" || e.Updated != "2026-12-02" || e.Page() != "https://pypi.org/project/paint-mcp/1.0.0/" {
		t.Errorf("%+v", e)
	}
	if _, err := c.Pack(); err == nil {
		t.Error("two servers are taken for the whole registry")
	}
	if e, ok := c.Find("io.github.zoe/blender-mcp"); !ok || e.Package != "zoe-blender" {
		t.Error("not found", e)
	}
	if _, ok := c.Find("io.github.old/blender"); ok {
		t.Error("what was taken down is still there")
	}
}

func TestSearch(t *testing.T) {
	c := &Catalogue{}
	add := func(who, name, about string) {
		e := Entry{Name: "io.github." + who + "/" + name, Kind: "npm", Package: name, Updated: "2026-12-01"}
		e.Plugin.Name, e.Plugin.Author, e.Plugin.Description = name, who, Text{"": about}
		c.Servers = append(c.Servers, e)
	}
	add("ann", "far", "talks to a blender somewhere")
	add("ann", "blenders", "many")
	add("ann", "blender", "one")
	for i := range 50 {
		add("many", fmt.Sprintf("blender-%02d", i), "from one account")
	}
	got, n := c.Search("  Blender ")
	if n != 53 || len(got) != shownMost {
		t.Fatal(n, len(got))
	}
	who := func(n int) (out []string) {
		for _, e := range got[:n] {
			out = append(out, e.Plugin.Author)
		}
		return
	}
	if w := who(6); !slices.Contains(w, "ann") || strings.Count(strings.Join(w, " "), "many") != 3 || got[5].Name != "io.github.ann/far" {
		t.Error(w, names(got[:6]))
	}
	if _, n := c.Search("github"); n != 0 {
		t.Error("every name holds github, so that says nothing:", n)
	}
	if got, _ := c.Search("blender somewhere"); names(got) != "io.github.ann/far" {
		t.Error(names(got))
	}
	if got, n := c.Search(" "); got != nil || n != 0 {
		t.Error("nothing asked", n)
	}
}

func onBranch(made int64, names ...string) []byte {
	c := Catalogue{Schema: 1, Made: made}
	for _, n := range names {
		e := Entry{Name: n, Kind: "npm", Package: "x"}
		json.Unmarshal([]byte(manifest("x", "X")), &e.Plugin)
		c.Servers = append(c.Servers, e)
	}
	for i := len(c.Servers); i < fewest; i++ {
		c.Servers = append(c.Servers, Entry{Name: fmt.Sprintf("z.filler/%d", i)}) // no plugin, so it falls away
	}
	b, _ := c.Pack()
	b, _ = SealCatalogue(b, []byte(`{}`))
	return b
}

func TestShelf(t *testing.T) { // not parallel
	now := time.Now().Unix()
	var sent []byte
	loads := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		loads++
		if sent == nil || q.URL.Path != "/"+Ours+"/catalogue/catalogue.json" {
			http.NotFound(w, q)
			return
		}
		w.Write(sent)
	}))
	defer s.Close()
	r, c := Raw, CDN
	defer func() { Raw, CDN = r, c }()
	Raw, CDN = s.URL, s.URL+"/cdn"
	var sum, by string
	good := true
	opt := Options{DataDir: t.TempDir(), Log: func(s string) { t.Log(s) }, Prove: func(_ []byte, x, workflow, ref string) error {
		if sum, by = x, workflow+"@"+ref; !good {
			return errors.New("no proof")
		}
		return nil
	}}
	get := func(sh *Shelf) string {
		t.Helper()
		c, err := sh.Get(context.Background())
		if err != nil {
			return "error"
		}
		return names(c.Servers)
	}
	sh := NewShelf(opt)
	if get(sh) != "error" {
		t.Error("nothing there, and no error")
	}
	sent = onBranch(now-60, "a/one")
	good = false
	if sh = NewShelf(opt); get(sh) != "error" {
		t.Error("taken without a proof")
	}
	good = true
	if sh = NewShelf(opt); get(sh) != "a/one" || by != "catalogue.yml@refs/heads/main" || len(sum) != 64 {
		t.Error("not read", by, sum)
	}
	n := loads
	if get(sh) != "a/one" || get(NewShelf(opt)) != "a/one" || loads != n {
		t.Error("read again for no reason")
	}
	// An old one is still better than none, and never replaced by an older one.
	old := now - 3*24*3600
	os.WriteFile(sh.file(), onBranch(old, "a/kept"), 0o600)
	sent = onBranch(old-5, "a/older")
	if sh = NewShelf(opt); get(sh) != "a/kept" {
		t.Error("an older one was taken")
	}
	sent = onBranch(now, "a/new")
	if get(sh) != "a/kept" {
		t.Error("it asks at every search")
	}
	if get(NewShelf(opt)) != "a/new" {
		t.Error("the newer one was not taken")
	}
}

func TestLicense(t *testing.T) { // not parallel
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, ok := map[string]string{
			"/@ann%2Fx/1.0.0":    `{"license":"MIT"}`,
			"/old/1.0.0":         `{"license":{"type":"BSD"}}`,
			"/pypi/x/1.0.0/json": `{"info":{"license_expression":"Apache-2.0"}}`,
			"/pypi/y/1.0.0/json": `{"info":{"license":"` + strings.Repeat("long ", 40) + `","classifiers":["A","License :: OSI Approved :: MIT License"]}}`,
			"/broken/1.0.0":      `<html>`,
		}[q.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, q)
			return
		}
		w.Write([]byte(b))
	}))
	defer s.Close()
	n, p := NPM, PyPI
	defer func() { NPM, PyPI = n, p }()
	NPM, PyPI = s.URL, s.URL
	for _, c := range []struct{ kind, pack, want string }{{"npm", "@ann/x", "MIT"}, {"npm", "old", ""}, {"pypi", "x", "Apache-2.0"}, {"pypi", "y", "MIT License"}, {"npm", "broken", ""}} {
		e := Entry{Kind: c.kind, Package: c.pack}
		e.Plugin.Version = "1.0.0"
		if got, err := e.License(t.Context()); err != nil || got != c.want {
			t.Errorf("%s: %q %v", c.pack, got, err)
		}
	}
	e := Entry{Kind: "npm", Package: "gone"}
	e.Plugin.Version = "1.0.0"
	if _, err := e.License(t.Context()); err == nil {
		t.Error("a version that was taken back can still be installed")
	}
	s.Close()
	if _, err := e.License(t.Context()); err != nil {
		t.Error("without the network the license is unknown, no more:", err)
	}
}
