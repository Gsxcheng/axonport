package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"hub.local/internal/plugin"
)

// counters stand in for GitHub's stars and the downloads of npm and PyPI.
type counters struct {
	mu     sync.Mutex
	stars  map[string]int
	weekly map[string]int
	asked  []string
	stuck  bool
	busy   int // so many questions to npm are refused first
	fail   int // so many questions for stars go wrong first
	slow   bool
}

func newCounters(t *testing.T) *counters { // not parallel: it replaces addresses
	c := &counters{stars: map[string]int{}, weekly: map[string]int{}}
	one := regexp.MustCompile(`(r\d+):repository\(owner:"([^"]+)",name:"([^"]+)"\)`)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		c.mu.Lock()
		if c.stuck && strings.HasPrefix(q.URL.Path, "/npm/") {
			c.mu.Unlock()
			<-q.Context().Done()
			return
		}
		defer c.mu.Unlock()
		at := q.URL.Path
		c.asked = append(c.asked, at)
		switch {
		case at == "/graphql":
			if c.fail > 0 {
				c.fail--
				fmt.Fprint(w, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":"slow down"}]}`)
				return
			}
			var body struct{ Query string }
			b, _ := io.ReadAll(q.Body)
			json.Unmarshal(b, &body)
			data, errs := map[string]any{}, []any{}
			for _, m := range one.FindAllStringSubmatch(body.Query, -1) {
				if n, ok := c.stars[m[2]+"/"+m[3]]; ok && q.Header.Get("Authorization") == "Bearer t" {
					data[m[1]] = map[string]any{"stargazerCount": n, "owner": map[string]string{"avatarUrl": fmt.Sprintf("https://avatars.githubusercontent.com/u/%d?v=4", 7000+n)}}
				} else {
					data[m[1]] = nil
					errs = append(errs, map[string]string{"type": "NOT_FOUND", "message": "none"})
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"data": data, "errors": errs})
		case strings.HasPrefix(at, "/npm/"):
			if c.busy--; c.slow || c.busy >= 0 {
				http.Error(w, "", 429)
				return
			}
			names := strings.Split(at[5:], ",")
			out := map[string]any{}
			for _, n := range names {
				if v, ok := c.weekly[n]; ok {
					out[n] = map[string]any{"downloads": v, "package": n}
				} else {
					out[n] = nil
				}
			}
			if len(names) > 1 {
				json.NewEncoder(w).Encode(out)
			} else if out[names[0]] == nil {
				http.NotFound(w, q)
			} else {
				json.NewEncoder(w).Encode(out[names[0]])
			}
		case strings.HasPrefix(at, "/pypi/"):
			v, ok := c.weekly[strings.TrimSuffix(at[6:], "/recent")]
			if !ok {
				http.NotFound(w, q)
				return
			}
			fmt.Fprintf(w, `{"data":{"last_day":1,"last_month":9,"last_week":%d},"type":"recent_downloads"}`, v)
		default:
			http.NotFound(w, q)
		}
	}))
	a, n, p, r, x, g, y := API, NPMCounts, PyPICounts, pause, npmPause, groupPause, pypiPause
	API, NPMCounts, PyPICounts, pause, npmPause, groupPause, pypiPause = s.URL, s.URL+"/npm", s.URL+"/pypi", time.Millisecond, 0, 0, 0
	t.Cleanup(func() {
		s.Close()
		API, NPMCounts, PyPICounts, pause, npmPause, groupPause, pypiPause = a, n, p, r, x, g, y
	})
	return c
}

func TestStars(t *testing.T) {
	c := newCounters(t)
	var ask []string
	for i := range 120 {
		c.stars[fmt.Sprintf("ann/r%d", i)] = i
		ask = append(ask, fmt.Sprintf("Ann/R%d", i))
	}
	c.fail = 1
	got, err := Stars(t.Context(), "t", append(ask, "bob/gone", "", `eve/x"){a}`, "Ann/R7"))
	if err != nil || len(got) != 120 || got["ann/r119"] != (Known{119, 7119}) || got["ann/r0"].Stars != 0 {
		t.Fatal(len(got), err)
	}
	if len(c.asked) != 4 { // three questions, one of them twice
		t.Error(c.asked)
	}
	if _, ok := got["bob/gone"]; ok {
		t.Error("a repository that is not there has stars")
	}
	if _, err := Stars(t.Context(), "", ask); err == nil {
		t.Error("asked without a token")
	}
	c.fail = 100
	if _, err := Stars(t.Context(), "t", ask); err == nil {
		t.Error("no answer is no error")
	}
}

func TestWeekly(t *testing.T) {
	c := newCounters(t)
	c.weekly = map[string]int{"a": 5, "b": 0, "@x/y": 7, "py-one": 9}
	log := func(s string) { t.Log(s) }
	all := []Package{{"npm", "a"}, {"npm", "b"}, {"npm", "none"}, {"npm", "@x/y"}, {"npm", "@x/none"}, {"pypi", "Py-One"}, {"pypi", "none"}, {"npm", "a"}}
	got := Weekly(t.Context(), all, log)
	if len(got) != 4 || got[all[0]] != 5 || got[all[3]] != 7 || got[all[5]] != 9 {
		t.Fatal(got)
	}
	if _, ok := got[all[1]]; !ok {
		t.Error("nobody downloaded it is something else than nobody knows")
	}
	if got := Weekly(t.Context(), all[:1], log); got[all[0]] != 5 { // npm answers one in another form
		t.Error(got)
	}
	c.stuck = true // npm hangs, and what PyPI says still comes in
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if got := Weekly(ctx, all, log); len(got) != 1 || got[Package{"pypi", "Py-One"}] != 9 {
		t.Error("one waits for the other", got)
	}
	c.stuck = false
	c.busy = 3 // npm wants a rest, and then goes on
	if got := Weekly(t.Context(), all, log); len(got) != 4 {
		t.Error("it does not wait", got)
	}
	c.slow, c.asked = true, nil
	if got := Weekly(t.Context(), all[3:6], log); len(got) != 1 || len(c.asked) != 5 {
		t.Error("it does not stop when it is told to", got, c.asked)
	}
}

func TestPackageOf(t *testing.T) {
	for args, want := range map[string]Package{
		"npx -y @a/b@1.2.3 --port 1":      {"npm", "@a/b"},
		"npx -y tool@1.0.0":               {"npm", "tool"},
		"npx tool":                        {"npm", "tool"},
		"uvx blender-mcp==1.2":            {"pypi", "blender-mcp"},
		"uvx --from pkg[all]==2 run":      {"pypi", "pkg"},
		"uvx --python 3.12 --with q==1 z": {"pypi", "q"},
		"docker run x@1":                  {},
		"npx -y ${set:name}@1":            {},
		"uvx tool":                        {},
	} {
		f := strings.Fields(args)
		got, ok := PackageOf(&plugin.Manifest{Run: &plugin.Command{Command: f[0], Args: f[1:]}})
		if ok != (want != Package{}) || ok && got != want {
			t.Error(args, got, ok)
		}
	}
	if _, ok := PackageOf(&plugin.Manifest{}); ok {
		t.Error("a package without a command")
	}
}

func TestHome(t *testing.T) {
	for _, x := range []struct {
		name, page, repo string
		sure             bool
	}{
		{"io.github.Ann/tool", "https://github.com/ann/Tool.git", "ann/Tool", true},
		{"io.github.eve/tool", "https://github.com/ann/tool", "ann/tool", false}, // stars of somebody else
		{"io.github.ann.eve/tool", "https://github.com/ann/tool", "ann/tool", false},
		{"com.example/tool", "https://github.com/example/tool/tree/main/a", "example/tool", false},
		{"io.github.ann/tool", "https://gitlab.com/ann/tool", "", false},
		{"io.github.ann/tool", "", "", false},
		{"io.github.ann/tool", "https://github.com.evil.example/ann/tool", "", false},
	} {
		e := Entry{Name: x.name}
		e.Plugin.Homepage = x.page
		if repo, sure := e.Home(); repo != x.repo || sure != x.sure {
			t.Error(x, repo, sure)
		}
	}
	// Ours are asked where the server lives; others count where their plugin lies.
	l := Listing{Repo: Ours, Plugin: plugin.Manifest{Homepage: "https://github.com/a/b/tree/main/src/x"}}
	if l.Home() != "a/b" {
		t.Error(l.Home())
	}
	if l.Repo = "eve/x"; l.Home() != "eve/x" {
		t.Error("borrowed", l.Home())
	}
}

func TestKind(t *testing.T) {
	l, err := Own(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"blender": "design", "openchatcut": "media", "telegram": "chat", "app-sandbox": "system", "excel": "docs", "fetch": "web",
		"filesystem": "system", "git": "dev", "memory": "ai", "time": "other", "premiere-pro": "media", "after-effects": "media", "google-workspace": "chat", "google-maps": "other",
		"chrome-devtools": "web", "playwright": "web", "notion": "docs", "github": "dev", "figma": "design", "photoshop": "design", "microsoft-365": "docs",
		"slack": "chat", "feishu": "chat"}
	for _, p := range l.Plugins {
		if got := Kind(&p.Plugin); got != want[p.Plugin.ID] {
			t.Error(p.Plugin.ID, got)
		}
	}
	if k := Kind(&plugin.Manifest{Name: "legitimate digital", Description: Text{"": "gitar"}}); k != "other" { // no word starts with git.
		t.Error(k)
	}
	if k := Kind(&plugin.Manifest{ID: "x", Name: "After Effects"}); k != "media" {
		t.Error(k)
	}
	for k := range kindWords {
		if !strings.Contains(strings.Join(Kinds, " ")+" ", k+" ") {
			t.Error("no shelf", k)
		}
	}
}

// The numbers of the list stay when nobody answers, and are not asked for each
// time that it is made.
func TestListNumbers(t *testing.T) {
	c := newCounters(t)
	five := 5
	l := func() *List {
		return &List{Made: time.Now().Unix(), Plugins: []Listing{{Repo: Ours, Path: "market/x", Tried: &Tried{}, Plugin: plugin.Manifest{Homepage: "https://github.com/a/b", Run: &plugin.Command{Command: "npx", Args: []string{"-y", "x@1"}}}}}}
	}
	c.stars["a/b"], c.weekly["x"] = 3, five
	log := func(s string) { t.Log(s) }
	first := l()
	first.star(t.Context(), "t", nil, log)
	first.count(t.Context(), nil, log)
	if p := first.Plugins[0]; p.Stars != 3 || p.Account != 7003 || p.Weekly == nil || *p.Weekly != 5 {
		t.Fatalf("%+v", p)
	}
	c.fail, c.asked = 100, nil
	next := l()
	next.star(t.Context(), "t", first, log)
	n := len(c.asked)
	next.count(t.Context(), first, log)
	if p := next.Plugins[0]; p.Stars != 3 || p.Account != 7003 || p.Weekly == nil || *p.Weekly != 5 || len(c.asked) != n {
		t.Errorf("%+v %v", p, c.asked)
	}
	if !Same(first, next) {
		t.Error("other")
	}
	if next.Plugins[0].Stars = 900; !Same(first, next) {
		t.Error("stars alone make a new list")
	}
	if next.Plugins[0].Stars = 0; Same(first, next) {
		t.Error("the first stars do not")
	}
	// A plugin that came since is asked for at once, and alone.
	more := func() *List {
		m := l()
		m.Plugins = append(m.Plugins, Listing{Repo: Ours, Path: "market/y", Plugin: plugin.Manifest{Run: &plugin.Command{Command: "npx", Args: []string{"-y", "y@1"}}}})
		return m
	}
	c.weekly["x"], c.asked = 6, nil
	without := more()
	without.count(t.Context(), first, log)
	if p := without.Plugins; *p[0].Weekly != 5 || p[1].Weekly != nil || len(c.asked) == 0 {
		t.Errorf("%v %v %v", *p[0].Weekly, p[1].Weekly, c.asked)
	}
	c.weekly["y"], c.asked = 7, nil
	with := more()
	with.count(t.Context(), without, log)
	if p := with.Plugins; *p[0].Weekly != 5 || p[1].Weekly == nil || *p[1].Weekly != 7 || strings.Contains(strings.Join(c.asked, " "), "x") {
		t.Errorf("%+v %v", p, c.asked)
	}
	if Same(without, with) {
		t.Error("the first downloads do not make a new list")
	}
	// Most of a day later all are asked for again.
	with.Made -= 21 * 3600
	later := more()
	if later.count(t.Context(), with, log); *later.Plugins[0].Weekly != 6 {
		t.Error("the old number stays")
	}
}
