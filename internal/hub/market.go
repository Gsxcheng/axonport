package hub

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"hub.local/internal/dial"
	"hub.local/internal/fetch"
	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

const github = "https://github.com/"

// MarketView is a listing of the market next to what is in place here.
type MarketView struct {
	market.Listing
	Key       string      `json:"key"`
	By        string      `json:"by"` // the account that the repository belongs to
	URL       string      `json:"url"`
	Home      string      `json:"home,omitempty"`    // owner/name of the server on GitHub
	HomeURL   string      `json:"homeUrl,omitempty"` // and its page
	Claimed   bool        `json:"claimed,omitempty"` // only its author says so
	Stars     *int        `json:"stars,omitempty"`   // of Home; none when unknown
	Shelf     string      `json:"shelf"`             // one of market.Kinds
	Icon      string      `json:"icon,omitempty"`    // see icons.go
	Wide      bool        `json:"wide,omitempty"`    // from the catalogue
	Supported bool        `json:"supported"`
	Command   []string    `json:"command"`
	Installed bool        `json:"installed"`       // from this very place
	Taken     string      `json:"taken,omitempty"` // name of another plugin with the same id
	Loose     bool        `json:"loose"`
	Withdrawn plugin.Text `json:"withdrawn,omitempty"`
}

type MarketState struct {
	market.View
	Plugins []MarketView `json:"plugins"`
}

// from is the Git address of a plugin; those that come with the program are in
// our repository too.
func (h *Hub) from(id string) (address, commit string) {
	s := h.store.Plugin(id).Source
	if s == nil && h.builtin(id) {
		return market.Listing{Repo: market.Ours, Path: "plugins/" + id}.Address().String(), ""
	}
	if s != nil && s.Kind == "git" {
		return s.URL, s.Commit
	}
	return "", ""
}

func (h *Hub) Market() MarketState {
	if h.opt.Market == nil {
		return MarketState{Plugins: []MarketView{}}
	}
	v := h.opt.Market.View()
	out := MarketState{View: v, Plugins: []MarketView{}}
	for _, l := range v.Plugins {
		p := plugin.Plugin{Manifest: l.Plugin}
		a := approval(&p)
		x := MarketView{Listing: l, Key: l.Key(), By: owner(l.Repo), URL: page(l), Supported: l.Plugin.Supported(h.opt.Headless),
			Command: a.Command, Loose: p.Loose(), Home: l.Home(), Shelf: market.Kind(&l.Plugin), Icon: listingLook(&l)}
		if x.Home != "" {
			x.HomeURL = github + x.Home
			if l.Repo == market.Ours { // may lead to a folder in there
				x.HomeURL = l.Plugin.Homepage
			}
			if l.Repo != market.Ours || l.Stars > 0 {
				x.Stars = &l.Stars
			}
		}
		if x.Command == nil && a.URL != "" {
			x.Command = []string{a.URL}
		}
		if r, err := h.runner(l.Plugin.ID); err == nil {
			if at, _ := h.from(l.Plugin.ID); l.Is(at) {
				x.Installed = true
			} else {
				x.Taken = r.name()
			}
		}
		out.Plugins = append(out.Plugins, x)
	}
	return out
}

func owner(repo string) string {
	for i, c := range repo {
		if c == '/' {
			return repo[:i]
		}
	}
	return repo
}

// page is where people can read the plugin.
func page(l market.Listing) string {
	at := github + l.Repo
	if l.Path == "" {
		return at
	}
	ref := l.Commit
	if ref == "" {
		ref = "HEAD"
	}
	return at + "/tree/" + ref + "/" + l.Path
}

// PrepareMarket downloads a plugin of the market, for the user to look at.
func (h *Hub) PrepareMarket(ctx context.Context, key string) (*Preview, error) {
	if h.opt.Market == nil {
		return nil, errors.New("no market")
	}
	l, ok := h.opt.Market.Find(key)
	if !ok {
		return nil, plugin.NewProblem("市场里已经没有这个插件了，刷新一下。", "The market no longer has this plugin. Load the page again.")
	}
	if l.Builtin && h.builtin(l.Plugin.ID) {
		return h.PrepareBuiltin(l.Plugin.ID)
	}
	// Another plugin with this id has settings, keys and permissions that are
	// not for this one.
	if r, err := h.runner(l.Plugin.ID); err == nil {
		if at, _ := h.from(l.Plugin.ID); !l.Is(at) {
			return nil, plugin.NewProblem("你已经有一个同代号的插件「"+r.name()+"」。先移除它，再装这个。",
				"You already have the plugin “"+r.name()+"” with the same id. Remove it first, then install this one.")
		}
	}
	a := l.Address()
	src := Source{Kind: "git", URL: a.String()}
	// Without the list, ours come from the program itself.
	if l.Repo == market.Ours && l.Commit == "" && h.opt.Own != nil {
		sub, err := fs.Sub(h.opt.Own, l.Path)
		if err != nil {
			return nil, err
		}
		return h.prepare(src, "", nil, func(dir string) (string, error) { return "", os.CopyFS(dir, sub) })
	}
	a.Ref = l.Commit
	get := func(mirror string) (*Preview, error) {
		v, err := h.prepare(src, l.Path, nil, func(dir string) (string, error) {
			c, err := fetch.GetVia(ctx, mirror, a, dir)
			if c == "" {
				c = l.Commit
			}
			return c, err
		})
		if err != nil {
			return nil, err
		}
		if len(v.Choices) > 0 { // more than one below this folder; the listing is for the folder itself
			h.Discard(v.Stage)
			return nil, plugin.NewProblem("那个仓库里的内容和市场里登记的不一样。", "The repository holds something else than the market says.")
		}
		if v.ID != l.Plugin.ID || (l.Digest != "" && v.Digest != l.Digest) {
			h.Discard(v.Stage)
			return nil, plugin.NewProblem("下载到的文件和市场里登记的不一样，没有安装。", "The files that came are not those the market knows, so nothing was installed.")
		}
		return v, nil
	}
	// The digest shows whether a mirror sent the right files.
	if m := dial.Get().Prefix; m != "" && l.Digest != "" {
		v, err := get(m)
		if err == nil {
			return v, nil
		}
		h.Log.Print("market: the mirror did not help: " + err.Error())
	}
	return get("")
}

type warning plugin.Text

// key stands for a warning, so that another one is shown again.
func (w warning) key() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(w["en"]+"\x00"+w["zh"])))[:16]
}

// withdrawn says why the market took a plugin out, or nothing.
func (h *Hub) withdrawn(id string) warning {
	if h.opt.Market == nil {
		return nil
	}
	at, commit := h.from(id)
	if at == "" {
		return nil
	}
	return warning(h.opt.Market.Why(at, commit))
}

// pulled says whether a plugin is kept off by such a warning.
func (h *Hub) pulled(id string) bool {
	why, c := h.withdrawn(id), h.store.Plugin(id)
	return why != nil && c.Approved != "" && c.Autostart && c.Despite != why.key()
}

// RefreshMarket reads the list again and stops what was withdrawn.
func (h *Hub) RefreshMarket(ctx context.Context, now bool) {
	if h.opt.Market == nil {
		return
	}
	h.opt.Market.Refresh(ctx, now)
	h.mu.Lock()
	var rs []*runner
	for _, r := range h.runners {
		rs = append(rs, r)
	}
	h.mu.Unlock()
	for _, r := range rs {
		if h.pulled(r.id()) && r.on() {
			h.Log.Print(r.id() + ": stopped, because the market took it out")
			r.stop()
		}
	}
}
