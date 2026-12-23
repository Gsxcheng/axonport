package hub

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/fetch"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

func TestMarket(t *testing.T) { // not parallel: it replaces addresses
	r := newRig(t)
	dir := r.h.opt.PluginsDir
	r.add("one", nil) // for a manifest whose program runs here
	manifest, err := os.ReadFile(filepath.Join(dir, "one", plugin.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	p, err := plugin.Load(filepath.Join(dir, "one"))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.h.Remove("one"); err != nil {
		t.Fatal(err)
	}
	commit, sent := strings.Repeat("a", 40), string(manifest)
	l := market.List{Schema: 1, Made: time.Now().Unix(), Plugins: []market.Listing{{Repo: "ann/one", Commit: commit, Digest: p.Digest, Plugin: p.Manifest}}}
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		asked = append(asked, q.URL.Path)
		switch {
		case strings.HasSuffix(q.URL.Path, "/market/market.json"):
			b, _ := json.Marshal(l)
			b, _ = market.Seal(b, []byte("{}"))
			w.Write(b)
		case strings.HasSuffix(q.URL.Path, "/ann/one/archive/"+commit+".zip"):
			w.Write(zipped(commit, map[string]string{"one-1/plugin.json": sent}))
		default:
			http.NotFound(w, q)
		}
	}))
	defer s.Close()
	defer func(a, b, c, d string) {
		market.API, market.Raw, market.CDN, fetch.GitHub = a, b, c, d
		dial.Set(dial.Settings{})
	}(market.API, market.Raw, market.CDN, fetch.GitHub)
	market.API, market.Raw, market.CDN, fetch.GitHub = s.URL, s.URL, s.URL, s.URL
	r.h.opt.Market = market.New(market.Options{DataDir: t.TempDir(), Builtin: &market.List{}, Log: func(s string) { t.Log(s) },
		Prove: func([]byte, string, string, string) error { return nil }})
	ctx := t.Context()
	r.h.RefreshMarket(ctx, true)
	v := r.h.Market()
	if len(v.Plugins) != 1 || v.Plugins[0].Installed || v.Plugins[0].Taken != "" || v.Plugins[0].By != "ann" || len(v.Plugins[0].Command) == 0 {
		t.Fatalf("%+v", v)
	}

	// Other files than the market knows do not get in, whoever sent them.
	sent = strings.Replace(sent, `"id"`, `"author": "eve", "id"`, 1)
	if _, err := r.h.PrepareMarket(ctx, "ann/one"); err == nil || r.staged() != 0 {
		t.Fatal("changed files:", err, r.staged())
	}
	dial.Set(dial.Settings{Prefix: s.URL + "/mirror/"})
	asked = nil
	if _, err := r.h.PrepareMarket(ctx, "ann/one"); err == nil || len(asked) != 2 || !strings.HasPrefix(asked[0], "/mirror/") {
		t.Fatal("it does not go on without the mirror:", err, asked)
	}
	sent = string(manifest)
	x, err := r.h.PrepareMarket(ctx, "ann/one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.h.Install(x.Stage, x.Digest, nil); err != nil {
		t.Fatal(err)
	}
	r.wait("one", Running)
	if g := r.h.store.Plugin("one").Source; g == nil || g.URL != "https://github.com/ann/one" || g.Commit != commit {
		t.Errorf("%+v", g)
	}
	if !r.h.Market().Plugins[0].Installed {
		t.Error("not shown as installed")
	}
	if _, err := r.h.PrepareMarket(ctx, "ann/none"); err == nil {
		t.Error("a plugin that is not listed")
	}

	// Another plugin with the same id does not get its keys and permissions.
	was := l.Plugins[0]
	l.Plugins[0].Repo = "eve/one"
	l.Made++
	r.h.RefreshMarket(ctx, true)
	if m := r.h.Market().Plugins[0]; m.Installed || m.Taken == "" {
		t.Errorf("%+v", m)
	}
	if _, err := r.h.PrepareMarket(ctx, "eve/one"); err == nil || r.staged() != 0 {
		t.Error("a stranger takes over a plugin:", err)
	}
	l.Plugins[0] = was

	// Taken out of the market: it stops, and only runs again for someone who
	// has read why.
	why := plugin.Text{"zh": "坏的", "en": "bad"}
	l.Made++
	l.Plugins, l.Withdrawn = nil, []market.Withdrawn{{Repo: "ann/one", Date: "2026-01-02", Why: why}}
	r.h.RefreshMarket(ctx, true)
	w := r.view("one")
	if w.State != Stopped || w.Withdrawn["en"] != "bad" || len(r.h.Health().Pulled) != 1 || len(r.h.Health().Bad) != 0 {
		t.Fatalf("%s %v %+v", w.State, w.Withdrawn, r.h.Health())
	}
	var ask *NeedsApproval
	if err := r.h.Start("one", ""); !errors.As(err, &ask) || ask.Withdrawn["en"] != "bad" {
		t.Fatal(err)
	}
	r.h.Autostart()
	if r.view("one").State != Stopped {
		t.Error("it starts by itself")
	}
	if err := r.h.Start("one", ask.Digest); err != nil {
		t.Fatal(err)
	}
	r.wait("one", Running)
	r.h.RefreshMarket(ctx, true)
	if r.view("one").State != Running || len(r.h.Health().Pulled) != 0 {
		t.Error("the user's word does not count")
	}
	l.Made++
	l.Withdrawn[0].Why = plugin.Text{"zh": "更坏", "en": "worse"}
	r.h.RefreshMarket(ctx, true)
	if r.view("one").State != Stopped {
		t.Error("a new reason is not shown")
	}
}
