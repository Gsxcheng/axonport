package hub

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

// Find is what somebody looks for in the market.
type Find struct {
	Asked string // words
	Shelf string // one of market.Kinds, or empty for all
	From  string // ours, authors or registry, or empty for all
	Sort  string // hot, stars or new
	Most  int    // how many to give
	Here  bool   // only what is on this computer, without waiting for more
}

// Shelf is one row of the first page.
type Shelf struct {
	ID      string       `json:"id"`
	Count   int          `json:"count"`
	Plugins []MarketView `json:"plugins,omitempty"`
}

// Discovery is the market as the page shows it: our plugins, those that authors
// list, and the servers of the catalogue, together.
type Discovery struct {
	All     int          `json:"all"`
	Found   int          `json:"found"`
	Shelves []Shelf      `json:"shelves"`           // with a few of each when nothing is looked for
	Plugins []MarketView `json:"plugins,omitempty"` // what was looked for
	Pick    *MarketView  `json:"pick,omitempty"`    // of the day
	Top     []MarketView `json:"top,omitempty"`     // by downloads
	Made    int64        `json:"made,omitempty"`    // unix time in ms, of the catalogue
	From    string       `json:"from"`              // where the list is from, see market.View
	Listed  int64        `json:"listed,omitempty"`  // and when that was made
	Wide    bool         `json:"wide"`              // the catalogue is in it
	Off     bool         `json:"off,omitempty"`     // the user does not want it
	Problem plugin.Text  `json:"problem,omitempty"` // why it is not
}

const (
	perShelf = 3
	topMost  = 5
	pickFrom = 100
	pickStar = 100
	findMost = 300
)

// found is a plugin before it is made ready for the page: there are too many to
// do that for all.
type found struct {
	list   *MarketView   // from the list
	entry  *market.Entry // or from the catalogue
	shelf  string
	stars  int
	weekly int
	date   string
	points int
}

func (f found) from() string {
	switch {
	case f.entry != nil:
		return "registry"
	case f.list.Tried != nil:
		return "ours"
	}
	return "authors"
}

func rank(f found) int {
	if f.from() == "ours" {
		return 0
	}
	return 1
}

func number(n *int) int {
	if n == nil {
		return -1
	}
	return *n
}

// Discover looks through everything that can be installed.
func (h *Hub) Discover(ctx context.Context, q Find) *Discovery {
	m := h.Market()
	d := &Discovery{Shelves: []Shelf{}, From: m.From, Listed: m.Made, Off: h.store.IsOff(FeatureCatalogue)}
	words := market.Words(q.Asked)
	var all []found
	for i := range m.Plugins {
		x := &m.Plugins[i]
		all = append(all, found{list: x, shelf: x.Shelf, stars: number(x.Stars), weekly: number(x.Weekly), points: x.points(words)})
	}
	if h.opt.Catalogue != nil && !d.Off {
		var c *market.Catalogue
		if q.Here {
			c = h.opt.Catalogue.Here()
		} else {
			var err error
			if c, err = h.opt.Catalogue.Get(ctx); err != nil {
				d.Problem = inWords(err)
			}
		}
		if c != nil {
			d.Made, d.Wide = c.Made*1000, true
			// What we wrote a plugin for is not shown a second time.
			ours := map[market.Package]bool{}
			for i := range m.Plugins {
				if p, ok := market.PackageOf(&m.Plugins[i].Plugin); ok {
					ours[p] = true
				}
			}
			for i := range c.Servers {
				e := &c.Servers[i]
				if ours[market.Package{Kind: e.Kind, Name: e.Package}] {
					continue
				}
				f := found{entry: e, shelf: e.Shelf, stars: number(e.Stars), weekly: number(e.Weekly), date: e.Updated}
				if len(words) > 0 {
					f.points = e.Points(words)
				}
				all = append(all, f)
			}
		}
	}
	d.All = len(all)
	// The shelves count what the words and the source leave.
	left := all[:0:0]
	count := map[string]int{}
	for _, f := range all {
		if len(words) > 0 && f.points == 0 || q.From != "" && f.from() != q.From {
			continue
		}
		count[f.shelf]++
		left = append(left, f)
	}
	order(left, q.Sort, len(words) > 0)
	view := func(l []found, n int) []MarketView {
		out := []MarketView{}
		for _, f := range spread(l, n) {
			out = append(out, h.shown(f))
		}
		return out
	}
	plain := len(words) == 0 && q.Shelf == "" && q.From == ""
	byShelf := map[string][]found{}
	for _, f := range left {
		byShelf[f.shelf] = append(byShelf[f.shelf], f)
	}
	for _, k := range market.Kinds {
		s := Shelf{ID: k, Count: count[k]}
		if plain && k != "other" {
			// Ours come first here: they say how they were tried.
			l := byShelf[k]
			slices.SortStableFunc(l, func(a, b found) int { return rank(a) - rank(b) })
			s.Plugins = view(l, perShelf)
		}
		d.Shelves = append(d.Shelves, s)
	}
	if !plain {
		if q.Shelf != "" {
			left = byShelf[q.Shelf]
		}
		d.Found = len(left)
		d.Plugins = view(left, min(max(q.Most, 1), findMost))
		return d
	}
	d.Found = d.All
	hot := slices.DeleteFunc(slices.Clone(all), func(f found) bool { return f.weekly <= 0 || !f.supported(h.opt.Headless) })
	order(hot, "hot", false)
	d.Top = view(hot, topMost)
	// One of the most used a day, the same for everybody. The date decides, and
	// a repository that only its author claims does not get the attention, nor
	// one with hardly any stars: downloads alone are easy to run up.
	hot = slices.DeleteFunc(hot, func(f found) bool {
		if f.stars < pickStar {
			return true
		}
		if f.entry == nil {
			return false
		}
		_, sure := f.entry.Home()
		return !sure
	})
	if n := min(len(hot), pickFrom); n > 0 {
		day := time.Now().Unix() / 86400
		v := h.shown(hot[int(day*37%int64(n))]) // 37 steps, so that it does not go down the list
		d.Pick = &v
	}
	return d
}

func inWords(err error) plugin.Text {
	if p, ok := err.(*plugin.Problem); ok {
		return p.Say
	}
	return plugin.Text{"": err.Error()}
}

// order sorts by what was asked for; how well the words fit comes first.
func order(l []found, by string, words bool) {
	slices.SortStableFunc(l, func(a, b found) int {
		fit := 0
		if words {
			fit = b.points - a.points
		}
		hot := cmp.Or(b.weekly-a.weekly, b.stars-a.stars)
		switch by {
		case "stars":
			return cmp.Or(b.stars-a.stars, hot, fit)
		case "new":
			return cmp.Or(strings.Compare(b.date, a.date), hot)
		}
		return cmp.Or(fit, hot)
	})
}

// spread takes the first n, but no more than three of one account before
// others had their turn: some hold thousands. A package that is registered
// more than once waits as well.
func spread(l []found, n int) []found {
	var first, later []found
	per, seen := map[string]int{}, map[string]bool{}
	for _, f := range l {
		if len(first) == n {
			break
		}
		who, again := f.from(), false
		if f.entry != nil {
			who = f.entry.Plugin.Author
			pack := f.entry.Kind + " " + f.entry.Package
			again, seen[pack] = seen[pack], true
		}
		if per[who]++; again || per[who] > 3 && who != "ours" {
			if len(later) < n {
				later = append(later, f)
			}
			continue
		}
		first = append(first, f)
	}
	first = append(first, later...)
	return first[:min(len(first), n)]
}

func (f found) supported(headless bool) bool {
	if f.entry != nil {
		return f.entry.Plugin.Supported(headless)
	}
	return f.list.Supported
}

func (h *Hub) shown(f found) MarketView {
	if f.entry != nil {
		return h.entryView(f.entry)
	}
	return *f.list
}

// points says how well a plugin of the list fits, with the same weights as in
// the catalogue.
func (v *MarketView) points(words []string) int {
	if len(words) == 0 {
		return 0
	}
	e := market.Entry{Name: "x/" + v.Plugin.ID, Package: v.Home, Plugin: v.Plugin}
	return e.Points(words)
}
