package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

func shelfOf(d *Discovery, id string) Shelf {
	for _, s := range d.Shelves {
		if s.ID == id {
			return s
		}
	}
	return Shelf{}
}

func keysOf(l []MarketView) string {
	var out []string
	for _, x := range l {
		out = append(out, x.Key)
	}
	return strings.Join(out, " ")
}

func TestDiscover(t *testing.T) {
	r := newRig(t)
	made := func(id, name, about, pack, home string) plugin.Manifest {
		return plugin.Manifest{Schema: 1, ID: id, Name: name, Version: "1.0.0", Homepage: home, Author: "someone", Description: plugin.Text{"": about}, Transport: "stdio",
			Run: &plugin.Command{Command: "npx", Args: []string{"-y", pack + "@1.0.0"}}}
	}
	c := market.Catalogue{Schema: 1, Made: time.Now().Unix()}
	add := func(who, name, about, home string, stars, weekly int, day string) {
		e := market.Entry{Name: "io.github." + who + "/" + name, Kind: "npm", Package: name, Updated: day, Plugin: made(name, name, about, name, home)}
		e.Plugin.Author = who
		if stars >= 0 {
			e.Stars = &stars
		}
		if weekly >= 0 {
			e.Weekly = &weekly
		}
		c.Servers = append(c.Servers, e)
	}
	add("ann", "blender-a", "x", "https://github.com/ann/blender-a", 500, 10, "2026-12-01")
	add("ann", "ours", "the same package that we start", "https://github.com/ann/ours", 5, 90000, "2026-12-01")
	add("bob", "video-b", "x", "https://github.com/famous/video", -1, 5000, "2026-12-20")
	add("cy", "blender-c", "x", "", -1, -1, "2026-12-24")
	for i := range 10 {
		add("many", fmt.Sprintf("blender-%d", i), "x", "https://github.com/many/all", 1, 100+i, "2026-11-01")
	}
	twice := c.Servers[2] // bob's package, registered by dan as well
	twice.Name, twice.Plugin.Author, twice.Plugin.Homepage = "io.github.dan/video-b", "dan", ""
	c.Servers = append(c.Servers, twice)
	for i := range 5000 { // as many as there have to be
		c.Servers = append(c.Servers, market.Entry{Name: "z/" + strings.Repeat("x", i%50+1)})
	}
	b, err := c.Pack()
	if err != nil {
		t.Fatal(err)
	}
	b, _ = market.SealCatalogue(b, []byte("{}"))
	data := t.TempDir()
	log, prove := func(s string) { t.Log(s) }, func([]byte, string, string, string) error { return nil }
	r.h.opt.Catalogue = market.NewShelf(market.Options{DataDir: data, Log: log, Prove: prove})
	r.h.opt.Market = market.New(market.Options{DataDir: t.TempDir(), Log: log, Prove: prove, Builtin: &market.List{Plugins: []market.Listing{
		{Repo: market.Ours, Path: "market/ours", Tried: &market.Tried{}, Plugin: made("ours", "Ours for Blender", "x", "ours", "https://github.com/up/stream/tree/main/a")},
		{Repo: "dee/tool", Plugin: made("tool", "Blender tool", "x", "tool", "https://github.com/famous/thing")},
	}}})

	// Without the catalogue on this computer there is what the list has.
	if d := r.h.Discover(t.Context(), Find{Here: true}); d.All != 2 || d.Wide || len(d.Shelves) != len(market.Kinds) {
		t.Fatalf("%+v", d)
	}
	os.WriteFile(filepath.Join(data, market.CatalogueFile), b, 0o600)
	d := r.h.Discover(t.Context(), Find{Here: true})
	if d.All != 16 || !d.Wide { // 14 of the catalogue: ours is not there twice
		t.Fatal(d.All, d.Wide)
	}
	s := shelfOf(d, "design")
	if s.Count != 14 || len(s.Plugins) != 3 || s.Plugins[0].Key != "Gsxcheng/axonport/market/ours" {
		t.Error(s.Count, keysOf(s.Plugins))
	}
	if o := s.Plugins[0]; o.Home != "up/stream" || o.HomeURL != "https://github.com/up/stream/tree/main/a" || o.Stars != nil {
		t.Errorf("%+v", o)
	}
	if v := shelfOf(d, "media"); v.Count != 2 || !v.Plugins[0].Claimed || v.Plugins[0].Home != "famous/video" || v.Plugins[0].Stars != nil {
		t.Errorf("%+v", v)
	}
	// One account fills no more than three places before others.
	if got := keysOf(d.Top); got != "io.github.bob/video-b io.github.many/blender-9 io.github.many/blender-8 io.github.many/blender-7 io.github.ann/blender-a" {
		t.Error(got)
	}
	if d.Pick == nil || d.Pick.Key != "io.github.ann/blender-a" { // the others have too few stars or somebody else's repository
		t.Errorf("%+v", d.Pick)
	}

	find := func(q Find) *Discovery {
		if q.Most == 0 {
			q.Most = 100
		}
		return r.h.Discover(t.Context(), q)
	}
	if d := find(Find{From: "authors"}); keysOf(d.Plugins) != "dee/tool" || d.Plugins[0].Home != "dee/tool" || d.Pick != nil {
		t.Errorf("%+v", d.Plugins)
	}
	if d := find(Find{From: "ours"}); d.Found != 1 || shelfOf(d, "design").Count != 1 {
		t.Error(d.Found)
	}
	if d := find(Find{Asked: "BLENDER", Shelf: "design", Sort: "new", Most: 1}); d.Found != 14 || keysOf(d.Plugins) != "io.github.cy/blender-c" {
		t.Error(d.Found, keysOf(d.Plugins))
	}
	if d := find(Find{Sort: "stars", Shelf: "design"}); d.Plugins[0].Key != "io.github.ann/blender-a" {
		t.Error(keysOf(d.Plugins))
	}

	if err := r.h.SetFeature(FeatureCatalogue, false); err != nil {
		t.Fatal(err)
	}
	if d := find(Find{}); d.All != 2 || !d.Off || d.Wide {
		t.Errorf("%+v", d)
	}
}

func TestFeatures(t *testing.T) {
	r := newRig(t)
	r.add("one", nil)
	c, _, err := r.h.Connect("one", "AI")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.h.HandOver("one", c.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := r.h.SetFeature(FeatureHand, false); err != nil {
		t.Fatal(err)
	}
	if r.h.store.Plugin("one").Connections[0].Handed {
		t.Error("still left to the other end")
	}
	if err := r.h.HandOver("one", c.ID, true); err == nil {
		t.Error("handed over although that is off")
	}
	if err := r.h.SetFeature(FeatureHand, true); err != nil || r.h.store.Plugin("one").Connections[0].Handed || len(r.h.View().Off) != 0 {
		t.Error("it came back by itself", err)
	}

	r.h.calls.put(Entry{ID: "a"})
	r.h.SetFeature(FeatureRecord, false)
	r.h.calls.put(Entry{ID: "b"})
	if l := r.h.Calls(); len(l) != 1 || l[0].ID != "a" {
		t.Error(l)
	}
	again, err := OpenStore(r.h.opt.DataDir)
	if err != nil || !again.IsOff(FeatureRecord) || again.IsOff(FeatureHand) {
		t.Error("not kept", err)
	}
	if r.h.SetFeature("asks", false) == nil {
		t.Error("something else can be switched off")
	}
}

func TestPrepareQuick(t *testing.T) { // not parallel: it replaces an address
	r := newRig(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.EscapedPath() != "/@ann%2Ftool/latest" {
			http.NotFound(w, q)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"version": "2.1.0"})
	}))
	defer s.Close()
	defer func(a string) { market.NPM = a }(market.NPM)
	market.NPM = s.URL
	for text, want := range map[string]string{
		"@ann/tool":         "npx -y @ann/tool@2.1.0",
		" @ann/tool@1.0.0 ": "npx -y @ann/tool@1.0.0",
		"uvx tool==3":       "uvx tool==3",
	} {
		v, err := r.h.PrepareQuick(t.Context(), text)
		if err != nil || strings.Join(v.Command, " ") != want {
			t.Errorf("%q: %+v %v", text, v, err)
			continue
		}
		r.h.Discard(v.Stage)
	}
	if _, err := r.h.PrepareQuick(t.Context(), "nothing"); err == nil || r.staged() != 0 {
		t.Error("a package that is not there", err)
	}
}
