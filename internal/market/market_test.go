package market

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/fetch"
	"hub.local/internal/plugin"
)

// hubs stands in for GitHub with a few repositories.
type hubs struct {
	repos  map[string]map[string]string // files by repository
	commit map[string]string
	list   []byte // on our branch
	loads  int
	down   bool // the search does not answer
}

func newHubs(t *testing.T) *hubs { // not parallel: it replaces the addresses
	g := &hubs{repos: map[string]map[string]string{}, commit: map[string]string{}}
	s := httptest.NewServer(g)
	a, r, c, f := API, Raw, CDN, fetch.GitHub
	API, Raw, CDN, fetch.GitHub = s.URL+"/api", s.URL+"/raw", s.URL+"/cdn", s.URL
	t.Cleanup(func() { s.Close(); API, Raw, CDN, fetch.GitHub = a, r, c, f; dial.Set(dial.Settings{}) })
	n, p, x, o, y := NPMCounts, PyPICounts, npmPause, groupPause, pypiPause // nobody there knows any downloads
	NPMCounts, PyPICounts, npmPause, groupPause, pypiPause = s.URL+"/npm", s.URL+"/pypi", 0, 0, 0
	t.Cleanup(func() { NPMCounts, PyPICounts, npmPause, groupPause, pypiPause = n, p, x, o, y })
	return g
}

func (g *hubs) add(repo string, files map[string]string) {
	g.repos[repo], g.commit[repo] = files, fmt.Sprintf("%040x", len(g.commit)+1)
}

func (g *hubs) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	at := q.URL.Path
	switch {
	case at == "/api/search/repositories" && !g.down:
		if q.URL.Query().Get("q") != "topic:"+Topic {
			http.Error(w, "what?", 422)
			return
		}
		items := []map[string]any{{"full_name": Ours}, {"full_name": "old/one", "archived": true}}
		for r := range g.repos {
			items = append(items, map[string]any{"full_name": r, "stargazers_count": len(r)})
		}
		json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "items": items})
	case at == "/raw/"+Ours+"/market/market.json" && g.list != nil:
		w.Write(g.list)
	case strings.HasSuffix(at, "/HEAD/plugin.json"):
		if f, ok := g.repos[strings.TrimSuffix(strings.TrimPrefix(at, "/raw/"), "/HEAD/plugin.json")]["plugin.json"]; ok {
			w.Write([]byte(f))
			return
		}
		http.NotFound(w, q)
	case strings.HasSuffix(at, ".git/info/refs"):
		l := g.commit[strings.TrimSuffix(at[1:], ".git/info/refs")] + " HEAD\x00caps\n"
		fmt.Fprintf(w, "001e# service=git-upload-pack\n0000%04x%s0000", len(l)+4, l)
	case strings.Contains(at, "/archive/"):
		repo, ref, _ := strings.Cut(at[1:], "/archive/")
		if ref != g.commit[repo]+".zip" {
			http.NotFound(w, q)
			return
		}
		g.loads++
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		z.SetComment(g.commit[repo])
		for n, text := range g.repos[repo] {
			f, _ := z.Create("x-1/" + n)
			f.Write([]byte(text))
		}
		z.Close()
		w.Write(b.Bytes())
	default:
		http.NotFound(w, q)
	}
}

func manifest(id, name string) string {
	return fmt.Sprintf(`{"schema":1,"id":%q,"name":%q,"version":"1","transport":"stdio","run":{"command":"uvx","args":["x==1"]}}`, id, name)
}

func keys(l []Listing) string {
	var out []string
	for _, x := range l {
		if x.Repo != Ours {
			out = append(out, x.Key())
		}
	}
	return strings.Join(out, " ")
}

const root = "../.."

func TestOwn(t *testing.T) {
	l, err := Own(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Plugins) < 10 {
		t.Error("only", len(l.Plugins))
	}
	ids := map[string]bool{}
	for _, p := range l.Plugins {
		m := p.Plugin
		if ids[m.ID] {
			t.Error("twice:", m.ID)
		}
		ids[m.ID] = true
		if p.Tried == nil || len(p.Tried.Systems) == 0 || m.License == "" || m.Author == "" || m.Homepage == "" || m.Description["zh"] == "" || m.Description["en"] == "" {
			t.Errorf("%s says too little: %+v", p.Key(), p)
		}
		if m.Loose() {
			t.Error(m.ID, "names no version")
		}
		if p.Builtin != strings.HasPrefix(p.Path, "plugins/") {
			t.Error(p.Path, p.Builtin)
		}
	}
}

func build(t *testing.T, before *List) *List {
	t.Helper()
	l, err := Build(t.Context(), root, strings.Repeat("e", 64), "", before, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	l.Made = time.Now().Unix()
	return l
}

func TestBuild(t *testing.T) {
	g := newHubs(t)
	g.add("ann/tool", map[string]string{"plugin.json": manifest("tool", "Tool\u202e\n of  Ann"), "server.py": "1"})
	g.add("bob/many", map[string]string{"a/plugin.json": manifest("a", "A"), "b/plugin.json": manifest("b", "B"), "README.md": ""})
	g.add("cy/none", map[string]string{"README.md": ""})
	g.add("dee/broken", map[string]string{"plugin.json": `{"schema":1}`})
	l := build(t, nil)
	if got := keys(l.Plugins); got != "ann/tool bob/many/a bob/many/b" {
		t.Fatal(got)
	}
	var tool Listing
	for _, p := range l.Plugins {
		if p.Repo == "ann/tool" {
			tool = p
		}
	}
	if tool.Plugin.Name != "Tool of Ann" || tool.Tried != nil || tool.Stars != 8 || tool.Commit != g.commit["ann/tool"] || len(tool.Digest) != 64 {
		t.Errorf("%+v", tool)
	}
	if l.Plugins[0].Tried == nil || l.Plugins[0].Digest == "" {
		t.Error("ours do not come first")
	}
	// What did not change is not downloaded again.
	g.loads = 0
	again := build(t, l)
	if g.loads != 2 || !Same(l, again) { // the two without a plugin are looked at each time
		t.Error(g.loads, Same(l, again))
	}
	g.repos["ann/tool"]["plugin.json"] = manifest("tool", "New")
	g.commit["ann/tool"] = strings.Repeat("f", 40)
	if next := build(t, l); Same(l, next) {
		t.Error("a new version is not seen")
	}
}

func TestOnlyOursCarriesOurWord(t *testing.T) {
	m, _ := plugin.Parse([]byte(manifest("x", "X")))
	l := Listing{Repo: "ann/tool", Tried: &Tried{Date: "2026-01-01"}, Builtin: true, Plugin: *m}
	if !l.tidy() || l.Tried != nil || l.Builtin {
		t.Errorf("%+v", l)
	}
	for _, bad := range []Listing{{Repo: "ann"}, {Repo: "ann/.."}, {Repo: "ann/x/y"}, {Repo: "ann/x", Path: "../up"}, {Repo: "ann/x", Path: "/a"}, {Repo: "ann/x", Commit: "HEAD"}} {
		if bad.Plugin = *m; bad.tidy() {
			t.Errorf("%+v passes", bad)
		}
	}
}

func TestWithdrawn(t *testing.T) {
	why := Text{"zh": "坏的", "en": "bad"}
	l := &List{Withdrawn: []Withdrawn{{Repo: "Ann/tool", Why: why}, {Repo: "bob/many", Path: "a", Commits: []string{"c1"}, Why: why}}}
	for from, want := range map[string]bool{
		"https://github.com/ann/tool c9": true, "https://github.com/ann/tool#sub c9": true, "https://github.com/ann/tool2 c9": false,
		"https://github.com/bob/many#a c1": true, "https://github.com/bob/many#a c2": false, "https://github.com/bob/many#ab c1": false,
		"https://github.com/bob/many/tree/main/a c1": true, "https://gitlab.com/ann/tool c9": false,
	} {
		a, c, _ := strings.Cut(from, " ")
		if got := l.Why(a, c) != nil; got != want {
			t.Error(from, got)
		}
	}
	for _, w := range []Withdrawn{{}, {Repo: "a/b", Date: "2026-01-02", Why: Text{"zh": "x"}}, {Repo: "a/b", Date: "today", Why: why}, {Repo: "a/b", Date: "2026-01-02", Why: why, Commits: []string{"abc"}}} {
		if w.check() == nil {
			t.Errorf("%+v passes", w)
		}
	}
}

// fine stands in for the proof: it is the sum itself.
func fine(proof []byte, sum, workflow, ref string) error {
	if string(proof) != `"`+sum+`"` || workflow != "market.yml" || ref != "refs/heads/main" {
		return errors.New("no proof")
	}
	return nil
}

func sealed(t *testing.T, l *List) []byte {
	b, _ := json.Marshal(l)
	s, err := Seal(b, fmt.Appendf(nil, `"%x"`, sha256.Sum256(b)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestClient(t *testing.T) {
	g := newHubs(t)
	g.add("ann/tool", map[string]string{"plugin.json": manifest("tool", "Tool")})
	own, err := Own(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	opt := Options{DataDir: t.TempDir(), Builtin: own, Log: func(s string) { t.Log(s) }, Prove: fine}
	c := New(opt)
	if v := c.View(); v.From != "builtin" || keys(v.Plugins) != "" || len(v.Plugins) != len(own.Plugins) {
		t.Fatal(v.From, keys(v.Plugins))
	}
	// Without a list it asks GitHub itself.
	c.Refresh(t.Context(), false)
	if v := c.View(); v.From != "github" || keys(v.Plugins) != "ann/tool" || v.Problem != "" {
		t.Fatal(v.From, keys(v.Plugins), v.Problem)
	}
	good := build(t, nil)
	good.Withdrawn = append(good.Withdrawn, Withdrawn{Repo: "eve/bad", Why: Text{"en": "bad"}})
	g.list = sealed(t, good)
	g.down = true
	c.Refresh(t.Context(), true)
	if v := c.View(); v.From != "list" || keys(v.Plugins) != "ann/tool" || v.Made != good.Made*1000 || c.Why("https://github.com/eve/bad", "") == nil {
		t.Fatal(v.From, keys(v.Plugins))
	}
	if l, ok := c.Find("ann/tool"); !ok || l.Digest == "" {
		t.Error(l, ok)
	}
	// A list that someone changed, or an older one, does not count.
	for name, b := range map[string][]byte{
		"changed": bytes.Replace(g.list, []byte("x==1"), []byte("x==2"), 1),
		"older":   sealed(t, &List{Schema: 1, Made: good.Made - 5}),
		"page":    []byte("<html>"),
	} {
		if bytes.Equal(b, g.list) {
			t.Fatal("nothing changed")
		}
		was := g.list
		g.list = b
		c.Refresh(t.Context(), true)
		if v := c.View(); keys(v.Plugins) != "ann/tool" || v.Plugins[0].Plugin.Run.Args == nil || c.Why("https://github.com/eve/bad", "") == nil {
			t.Error(name, "got in")
		}
		g.list = was
	}
	// It is there after a start without a network, and a changed file is not.
	if v := New(opt).View(); v.From != "list" {
		t.Error("not kept")
	}
	os.WriteFile(opt.DataDir+"/"+File, bytes.Replace(g.list, []byte("x==1"), []byte("x==2"), 1), 0o600)
	if v := New(opt).View(); v.From != "builtin" {
		t.Error("a changed file counts")
	}
}

func TestMirror(t *testing.T) {
	g := newHubs(t)
	asked := []string{}
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		asked = append(asked, q.URL.Path)
		w.Write(g.list)
	}))
	defer m.Close()
	good := &List{Schema: 1, Made: 5}
	g.list = sealed(t, good)
	dial.Set(dial.Settings{Prefix: m.URL + "/"})
	c := New(Options{DataDir: t.TempDir(), Builtin: &List{}, Log: func(string) {}, Prove: fine})
	c.Refresh(context.Background(), true)
	if len(asked) != 1 || !strings.HasSuffix(asked[0], "/raw/"+Ours+"/market/market.json") || c.View().From != "list" && c.View().From != "github" {
		t.Error(asked, c.View().From)
	}
}
