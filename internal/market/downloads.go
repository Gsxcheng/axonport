package market

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/plugin"
)

// replaced by tests
var (
	NPMCounts  = "https://api.npmjs.org/downloads/point/last-week"
	PyPICounts = "https://pypistats.org/api/packages"
)

// Package is where a program is fetched from: npm or pypi, and its name there.
type Package struct{ Kind, Name string }

// PackageOf finds the package in the command of a plugin.
func PackageOf(m *plugin.Manifest) (Package, bool) {
	if m.Run == nil {
		return Package{}, false
	}
	for _, a := range m.Run.Args {
		switch m.Run.Command {
		case "npx":
			if strings.HasPrefix(a, "-") {
				continue
			}
			if i := strings.LastIndex(a, "@"); i > 0 {
				a = a[:i]
			}
			return Package{"npm", a}, a != "" && !strings.Contains(a, "$")
		case "uvx":
			if name, _, ok := strings.Cut(a, "=="); ok && !strings.HasPrefix(a, "-") {
				name, _, _ = strings.Cut(name, "[")
				return Package{"pypi", name}, true
			}
		}
	}
	return Package{}, false
}

// How many are asked one by one. npm counts packages with a scope only that
// way, and PyPI's counts come from volunteers who ask for thirty questions a
// minute at most, so the rest stays unknown.
const (
	npmAtOnce = 128
	npmSingle = 2000
	pypiMost  = 250
)

var npmPause, groupPause, pypiPause = 250 * time.Millisecond, 3 * time.Second, 2200 * time.Millisecond // changed by tests

// countFor is how long the catalogue is asked for downloads.
const countFor = 25 * time.Minute

var errEnough = errors.New("asked too often")

// Weekly asks how often packages were downloaded in the last week. Those that
// matter most come first, because not all can be asked. One without an answer
// is missing in the result.
func Weekly(ctx context.Context, all []Package, log func(string)) map[Package]int {
	out := map[Package]int{}
	var mu sync.Mutex
	note := func(p Package, n int) { mu.Lock(); out[p] = n; mu.Unlock() }
	var plain, scoped, pypi []string
	seen := map[Package]bool{}
	for _, p := range all {
		switch {
		case seen[p]:
		case p.Kind == "pypi":
			pypi = append(pypi, p.Name)
		case strings.HasPrefix(p.Name, "@"):
			scoped = append(scoped, p.Name)
		default:
			plain = append(plain, p.Name)
		}
		seen[p] = true
	}
	type count struct {
		N    *int   `json:"downloads"`
		Name string `json:"package"`
	}
	npm := func(names []string) error {
		b, err := counted(ctx, NPMCounts+"/"+strings.Join(names, ","))
		if err != nil {
			return err
		}
		got := map[string]*count{}
		if len(names) == 1 {
			var one count
			err = json.Unmarshal(b, &one)
			got[names[0]] = &one
		} else {
			err = json.Unmarshal(b, &got)
		}
		for name, c := range got {
			if c != nil && c.N != nil && c.Name == name {
				note(Package{"npm", name}, *c.N)
			}
		}
		return err
	}
	ask := func(what string, n int, pause time.Duration, f func(i int) error) {
		failed := 0
		for i := range n {
			err := f(i)
			if err != nil && !errors.Is(err, errMissing) {
				failed++
				if errors.Is(err, errEnough) || failed > 20 || ctx.Err() != nil {
					log(fmt.Sprintf("%s: stopped after %d of %d: %v", what, i, n, err))
					return
				}
			}
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
	}
	// The two are asked side by side, so that a slow one does not use up the
	// time of the other.
	var both sync.WaitGroup
	both.Go(func() {
		groups := slices.Collect(slices.Chunk(plain, npmAtOnce))
		ask("npm", len(groups), groupPause, func(i int) error { return npm(groups[i]) })
		scoped = scoped[:min(len(scoped), npmSingle)]
		ask("npm, one by one", len(scoped), npmPause, func(i int) error { return npm(scoped[i : i+1]) })
	})
	pypi = pypi[:min(len(pypi), pypiMost)]
	ask("PyPI", len(pypi), pypiPause, func(i int) error {
		b, err := counted(ctx, PyPICounts+"/"+strings.ToLower(pypi[i])+"/recent")
		if err != nil {
			return err
		}
		var r struct {
			Data struct {
				Week *int `json:"last_week"`
			} `json:"data"`
		}
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		if r.Data.Week != nil {
			note(Package{"pypi", pypi[i]}, *r.Data.Week)
		}
		return nil
	})
	both.Wait()
	return out
}

// counted waits longer each time that it is told to slow down, up to two minutes.
func counted(ctx context.Context, address string) ([]byte, error) {
	for try := 0; ; try++ {
		b, err := get(ctx, address, "", 4<<20)
		var s status
		if !errors.As(err, &s) || s != http.StatusTooManyRequests {
			return b, err
		}
		if try == 3 {
			return nil, errEnough
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(6 * pause << try):
		}
	}
}

// count fills in the downloads of the catalogue, of those with many stars first.
func (c *Catalogue) count(ctx context.Context, log func(string)) {
	order := make([]*Entry, len(c.Servers))
	for i := range c.Servers {
		order[i] = &c.Servers[i]
	}
	slices.SortStableFunc(order, func(a, b *Entry) int { return cmp.Compare(b.stars(), a.stars()) })
	var all []Package
	for _, e := range order {
		all = append(all, Package{e.Kind, e.Package})
	}
	// npm slows down whoever asks for one package at a time, so there is an end.
	asking, stop := context.WithTimeout(ctx, countFor)
	defer stop()
	got := Weekly(asking, all, log)
	known := 0
	for _, e := range order {
		if n, ok := got[Package{e.Kind, e.Package}]; ok {
			e.Weekly = &n
			known++
		}
	}
	log(fmt.Sprintf("%d of them with their downloads", known))
}

// count does the same for the list. It is made every half hour, so numbers stay
// for most of a day, and only a plugin that has none is asked for at once.
func (l *List) count(ctx context.Context, before *List, log func(string)) {
	was := map[string]*int{}
	if before != nil && time.Since(time.Unix(before.Made, 0)) < 20*time.Hour {
		for _, x := range before.Plugins {
			was[x.Key()] = x.Weekly
		}
	}
	var ask []Package
	for i := range l.Plugins {
		p := &l.Plugins[i]
		p.Weekly = was[p.Key()]
		if k, ok := PackageOf(&p.Plugin); ok && p.Weekly == nil {
			ask = append(ask, k)
		}
	}
	if len(ask) == 0 {
		return
	}
	got := Weekly(ctx, ask, log)
	for i := range l.Plugins {
		p := &l.Plugins[i]
		if k, ok := PackageOf(&p.Plugin); ok && p.Weekly == nil {
			if n, ok := got[k]; ok {
				p.Weekly = &n
			}
		}
	}
}

// Latest is the newest version of an npm package, or nothing when there is no
// such package.
func Latest(ctx context.Context, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b, err := get(ctx, NPM+"/"+strings.Replace(name, "/", "%2F", 1)+"/latest", "", 4<<20)
	if errors.Is(err, errMissing) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var d struct {
		Version string `json:"version"`
	}
	return d.Version, json.Unmarshal(b, &d)
}
