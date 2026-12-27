package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

// registered is the kind of a Source whose URL is a name in the MCP Registry.
const registered = "registry"

// CatalogueView is what a search in the whole catalogue gives.
type CatalogueView struct {
	Made    int64        `json:"made"` // unix time in ms
	All     int          `json:"all"`
	Found   int          `json:"found"`
	Plugins []MarketView `json:"plugins"`
}

// SearchCatalogue looks among the servers of other people that nobody reviewed.
func (h *Hub) SearchCatalogue(ctx context.Context, asked string) (*CatalogueView, error) {
	if h.opt.Catalogue == nil {
		return nil, errors.New("no catalogue")
	}
	c, err := h.opt.Catalogue.Get(ctx)
	if err != nil {
		return nil, err
	}
	hits, n := c.Search(asked)
	v := &CatalogueView{Made: c.Made * 1000, All: len(c.Servers), Found: n, Plugins: []MarketView{}}
	for _, e := range hits {
		p := plugin.Plugin{Manifest: e.Plugin}
		x := MarketView{Listing: market.Listing{Repo: e.Name, Plugin: e.Plugin}, Key: e.Name, By: e.Plugin.Author, URL: e.Page(),
			Supported: e.Plugin.Supported(h.opt.Headless), Command: approval(&p).Command, Loose: p.Loose(), Stars: e.Stars}
		if repo, sure := e.Home(); repo != "" {
			x.Home, x.HomeURL, x.Claimed = repo, github+repo, !sure
		}
		_, x.Installed = h.registeredAs(e.Name)
		v.Plugins = append(v.Plugins, x)
	}
	return v, nil
}

// registeredAs is the id under which a server of the registry is in place here.
func (h *Hub) registeredAs(name string) (string, bool) {
	h.mu.Lock()
	ids := make([]string, 0, len(h.runners))
	for id := range h.runners {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		if s := h.store.Plugin(id).Source; s != nil && s.Kind == registered && s.URL == name {
			return id, true
		}
	}
	return "", false
}

// PrepareCatalogue makes a plugin of a server in the catalogue, for the user to
// look at. Nothing is fetched but what license its author gives.
func (h *Hub) PrepareCatalogue(ctx context.Context, name string) (*Preview, error) {
	if h.opt.Catalogue == nil {
		return nil, errors.New("no catalogue")
	}
	c, err := h.opt.Catalogue.Get(ctx)
	if err != nil {
		return nil, err
	}
	e, ok := c.Find(name)
	if !ok {
		return nil, plugin.NewProblem("目录里已经没有它了，多半是作者撤下了。", "The catalogue no longer has it. Most likely its author took it back.")
	}
	m := e.Plugin
	if m.License, err = e.License(ctx); err != nil {
		return nil, err
	}
	if id, ok := h.registeredAs(name); ok {
		m.ID = id // with its token, settings and permissions
	} else {
		for n, base := 2, m.ID; h.Has(m.ID); n++ {
			m.ID = fmt.Sprintf("%s-%d", base, n)
		}
	}
	return h.prepare(Source{Kind: registered, URL: name}, "", nil, func(dir string) (string, error) {
		b, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return "", err
		}
		return "", os.WriteFile(filepath.Join(dir, plugin.ManifestName), append(b, '\n'), 0o644)
	})
}

// newerInCatalogue compares versions only: the license is not in the catalogue,
// and so the files of a plugin differ from it.
func (h *Hub) newerInCatalogue(ctx context.Context, p *plugin.Plugin, name string) (*Newer, error) {
	if h.opt.Catalogue == nil {
		return nil, nil
	}
	c, err := h.opt.Catalogue.Get(ctx)
	if err != nil {
		return nil, err
	}
	var n *Newer
	if e, ok := c.Find(name); ok && e.Plugin.Version != p.Version {
		n = &Newer{Version: e.Plugin.Version}
	}
	h.updates.keep(p.ID, seenAt{"", p.Digest, n})
	return n, nil
}
