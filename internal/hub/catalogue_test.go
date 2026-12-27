package hub

import (
	"encoding/json"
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

func TestCatalogue(t *testing.T) { // not parallel: it replaces addresses
	r := newRig(t)
	dir := r.h.opt.PluginsDir
	r.add("one", nil) // its program runs here
	p, err := plugin.Load(filepath.Join(dir, "one"))
	if err != nil {
		t.Fatal(err)
	}
	license := "MIT"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if license == "" {
			http.NotFound(w, q)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"license": license})
	}))
	defer s.Close()
	defer func(a string) { market.NPM = a }(market.NPM)
	market.NPM = s.URL

	data := t.TempDir()
	write := func(version string) {
		m := p.Manifest
		m.Version, m.License, m.Access = version, "", nil
		c := market.Catalogue{Schema: 1, Made: time.Now().Unix(), Servers: []market.Entry{{Name: "io.github.ann/one", Kind: "npm", Package: "one", Updated: "2026-12-01", Plugin: m}}}
		for i := range 5000 { // as many as there have to be
			c.Servers = append(c.Servers, market.Entry{Name: "z/" + strings.Repeat("x", i%50+1)})
		}
		b, err := c.Pack()
		if err != nil {
			t.Fatal(err)
		}
		b, _ = market.SealCatalogue(b, []byte("{}"))
		os.WriteFile(filepath.Join(data, market.CatalogueFile), b, 0o600)
		r.h.opt.Catalogue = market.NewShelf(market.Options{DataDir: data, Log: func(s string) { t.Log(s) }, Prove: func([]byte, string, string, string) error { return nil }})
	}
	write("1.0.0")
	ctx := t.Context()
	find := func() MarketView {
		t.Helper()
		v := r.h.Discover(ctx, Find{Asked: "one", Most: 10})
		if v.Problem != nil || len(v.Plugins) != 1 || v.All != 1 {
			t.Fatalf("%+v", v)
		}
		return v.Plugins[0]
	}
	if x := find(); x.Installed || x.Key != "io.github.ann/one" || len(x.Command) == 0 || x.Tried != nil {
		t.Errorf("%+v", x)
	}

	// The id is in use, so it gets another one and nothing of the other plugin.
	v, err := r.h.PrepareCatalogue(ctx, "io.github.ann/one")
	if err != nil || v.ID != "one-2" || v.License != "MIT" || v.Replaces != nil || len(v.Free) != 0 {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := r.h.Install(v.Stage, v.Digest, nil); err != nil {
		t.Fatal(err)
	}
	r.wait("one-2", Running)
	if !find().Installed {
		t.Error("not shown as installed")
	}
	if s := r.h.store.Plugin("one-2").Source; s == nil || s.Kind != registered || s.URL != "io.github.ann/one" {
		t.Errorf("%+v", s)
	}

	// Nothing new, then a new version, in the place of the old one.
	if n, failed := r.h.CheckPlugins(ctx); n != 0 || len(failed) != 0 {
		t.Error(n, failed)
	}
	write("1.1.0")
	if n, failed := r.h.CheckPlugins(ctx); n != 1 || len(failed) != 0 {
		t.Error(n, failed)
	}
	v, err = r.h.PrepareUpdate(ctx, "one-2")
	if err != nil || v.ID != "one-2" || v.Version != "1.1.0" || v.Replaces == nil || v.Replaces.Moved {
		t.Fatalf("%+v %v", v, err)
	}
	r.h.Discard(v.Stage)

	license = ""
	if _, err := r.h.PrepareCatalogue(ctx, "io.github.ann/one"); err == nil {
		t.Error("a version that was taken back")
	}
	if _, err := r.h.PrepareCatalogue(ctx, "io.github.ann/none"); err == nil || r.staged() != 0 {
		t.Error("one that is not there", r.staged())
	}
}
