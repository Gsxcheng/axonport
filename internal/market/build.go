package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/fetch"
	"hub.local/internal/plugin"
)

// replaced by tests
var (
	API = "https://api.github.com"
	Raw = "https://raw.githubusercontent.com"
	CDN = "https://cdn.jsdelivr.net"
)

// Own reads the plugins of our repository from its files: plugins/ comes with
// the program, market/ is what we tried besides.
func Own(root fs.FS) (*List, error) {
	l := &List{Schema: schema, Plugins: []Listing{}, Withdrawn: []Withdrawn{}}
	var book struct {
		Tried     map[string]*Tried `json:"tried"` // by folder
		Withdrawn []Withdrawn       `json:"withdrawn"`
	}
	b, err := fs.ReadFile(root, "market/book.json")
	if err == nil {
		err = json.Unmarshal(b, &book)
	}
	if err != nil {
		return nil, fmt.Errorf("market/book.json: %w", err)
	}
	for _, w := range book.Withdrawn {
		if err := w.check(); err != nil {
			return nil, err
		}
		l.Withdrawn = append(l.Withdrawn, w)
	}
	for _, dir := range []string{"plugins", "market"} {
		found, _ := fs.Glob(root, dir+"/*/"+plugin.ManifestName)
		for _, f := range found {
			b, err := fs.ReadFile(root, f)
			if err != nil {
				return nil, err
			}
			m, err := plugin.Parse(b)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f, err)
			}
			at := path.Dir(f)
			t := book.Tried[at]
			if t == nil {
				return nil, fmt.Errorf("market/book.json does not say how %s was tried", at)
			}
			if m.Author == "" {
				m.Author = t.Author
			}
			x := Listing{Repo: Ours, Path: at, Tried: t, Builtin: dir == "plugins", Plugin: *m}
			if x.tidy() && l.Why(x.Address().String(), "") == nil {
				l.Plugins = append(l.Plugins, x)
			}
		}
	}
	l.sort()
	return l, nil
}

type repository struct {
	Name     string `json:"full_name"`
	Stars    int    `json:"stargazers_count"`
	Archived bool   `json:"archived"`
	Owner    struct {
		ID int64 `json:"id"`
	} `json:"owner"`
}

// search asks GitHub for the repositories with our topic, those with the most
// stars first.
func search(ctx context.Context, token string, pages int) ([]repository, error) {
	var out []repository
	for page := 1; page <= pages; page++ {
		q := url.Values{"q": {"topic:" + Topic}, "sort": {"stars"}, "per_page": {"100"}, "page": {fmt.Sprint(page)}}
		b, err := get(ctx, API+"/search/repositories?"+q.Encode(), token, 8<<20)
		if err != nil {
			return nil, err
		}
		var r struct {
			Total int          `json:"total_count"`
			Items []repository `json:"items"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		for _, x := range r.Items {
			if !x.Archived && !strings.EqualFold(x.Name, Ours) && repoRe.MatchString(x.Name) {
				out = append(out, x)
			}
		}
		if len(r.Items) < 100 {
			break
		}
	}
	return out, nil
}

var errMissing = errors.New("not found")

// status is an answer that is none.
type status int

func (s status) Error() string { return fmt.Sprintf("%d %s", int(s), http.StatusText(int(s))) }

func get(ctx context.Context, address, token string, most int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := dial.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errMissing
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %w", req.URL.Host, status(resp.StatusCode))
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New(req.URL.Host + ": the answer is too large")
	}
	return b, err
}

// each runs f for every index, a few at a time.
func each(n, atOnce int, f func(i int)) {
	var wg sync.WaitGroup
	slot := make(chan struct{}, atOnce)
	for i := range n {
		wg.Add(1)
		slot <- struct{}{}
		go func() { defer func() { <-slot; wg.Done() }(); f(i) }()
	}
	wg.Wait()
}

const (
	perRepo = 20       // plugins of one repository
	perFile = 64 << 10 // bytes of one plugin.json
)

// Build makes the list for the branch. before is the list that is there now, or
// nil: a repository that did not change is not downloaded again. commit is of
// our own files.
func Build(ctx context.Context, root string, commit, token string, before *List, log func(string)) (*List, error) {
	l, err := Own(os.DirFS(root))
	if err != nil {
		return nil, err
	}
	for i := range l.Plugins {
		p, err := plugin.Load(filepath.Join(root, filepath.FromSlash(l.Plugins[i].Path)))
		if err != nil {
			return nil, err
		}
		l.Plugins[i].Commit, l.Plugins[i].Digest = commit, p.Digest
	}
	l.star(ctx, token, before, log)
	repos, err := search(ctx, token, 10)
	if err != nil {
		return nil, err
	}
	found := make([][]Listing, len(repos))
	each(len(repos), 6, func(i int) {
		r := repos[i]
		var old []Listing
		if before != nil {
			for _, x := range before.Plugins {
				if x.Repo == r.Name {
					old = append(old, x)
				}
			}
		}
		got, err := look(ctx, r, old)
		if err != nil {
			log(r.Name + ": " + err.Error())
			var p *plugin.Problem
			if !errors.As(err, &p) || ctx.Err() != nil {
				got = old // the network, perhaps
			}
		}
		for j := range got {
			got[j].Stars, got[j].Account = r.Stars, r.Owner.ID
		}
		found[i] = got
	})
	for _, f := range found {
		for _, x := range f {
			if l.Why(x.Address().String(), x.Commit) == nil {
				l.Plugins = append(l.Plugins, x)
			}
		}
	}
	l.sort()
	l.count(ctx, before, log)
	return l, ctx.Err()
}

func look(ctx context.Context, r repository, old []Listing) ([]Listing, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	a := address(r.Name, "")
	at, err := fetch.Head(ctx, a)
	if err != nil {
		return nil, err
	}
	if at != "" && len(old) > 0 && old[0].Commit == at {
		return old, nil
	}
	if a.Ref = at; at == "" {
		return nil, errors.New("its commit cannot be told")
	}
	dir, err := os.MkdirTemp("", "market-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if _, err := fetch.Get(ctx, a, dir); err != nil {
		return nil, err
	}
	folders, err := fetch.Plugins(dir, "")
	if err != nil {
		return nil, err
	}
	var out []Listing
	for _, f := range folders {
		if len(out) == perRepo {
			break
		}
		full := filepath.Join(dir, filepath.FromSlash(f))
		if i, err := os.Stat(filepath.Join(full, plugin.ManifestName)); err != nil || i.Size() > perFile {
			continue
		}
		p, err := plugin.Load(full)
		if err != nil {
			if len(folders) == 1 {
				return nil, plugin.NewProblem("plugin.json："+err.Error(), "plugin.json: "+err.Error())
			}
			continue
		}
		_, inside, _ := strings.Cut(f, "/") // archives are packed in one folder
		x := Listing{Repo: r.Name, Path: inside, Commit: at, Digest: p.Digest, Plugin: p.Manifest}
		if x.tidy() {
			out = append(out, x)
		}
	}
	return out, nil
}

// Direct asks GitHub itself, for when the list cannot be had. It only sees a
// plugin.json at the top of a repository.
func Direct(ctx context.Context) ([]Listing, error) {
	repos, err := search(ctx, "", 1)
	if err != nil {
		return nil, err
	}
	found := make([]*Listing, len(repos))
	each(len(repos), 8, func(i int) {
		b, err := get(ctx, Raw+"/"+repos[i].Name+"/HEAD/"+plugin.ManifestName, "", perFile)
		if err != nil {
			return
		}
		if m, err := plugin.Parse(b); err == nil {
			x := Listing{Repo: repos[i].Name, Stars: repos[i].Stars, Account: repos[i].Owner.ID, Plugin: *m}
			if x.tidy() {
				found[i] = &x
			}
		}
	})
	out := []Listing{}
	for _, x := range found {
		if x != nil {
			out = append(out, *x)
		}
	}
	return out, ctx.Err()
}

// Same says whether two lists hold the same, apart from when they were made
// and from the numbers, which change all the time. The first number of a plugin
// counts as a change, so that people see it soon.
func Same(a, b *List) bool {
	plain := func(l *List) string {
		if l == nil {
			return ""
		}
		c := *l
		c.Made, c.Plugins = 0, slices.Clone(l.Plugins)
		for i := range c.Plugins {
			c.Plugins[i].Stars = min(c.Plugins[i].Stars, 1)
			if c.Plugins[i].Weekly != nil {
				c.Plugins[i].Weekly = new(int)
			}
		}
		slices.SortFunc(c.Plugins, func(a, b Listing) int { return strings.Compare(a.Key(), b.Key()) })
		out, _ := json.Marshal(c)
		return string(out)
	}
	return plain(a) == plain(b)
}
