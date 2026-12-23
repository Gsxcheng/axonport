package market

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/update"
)

const (
	keep  = 10 * time.Minute // before the list is read again
	stale = 72 * time.Hour   // the workflow writes at least once a day, so then something is wrong
	most  = 16 << 20
)

// Client reads the list for this program.
type Client struct {
	opt Options

	work sync.Mutex // one read at a time

	mu     sync.Mutex
	list   *List // ours only, until a list was read
	direct []Listing
	from   string // builtin, list, github
	looked time.Time
	err    error
}

type Options struct {
	DataDir string
	Builtin *List // of our own plugins, as this version came with them
	Log     func(string)
	Prove   func(proof []byte, sum, workflow, ref string) error // changed by tests
}

func New(opt Options) *Client {
	if opt.Prove == nil {
		opt.Prove = update.Prove
	}
	c := &Client{opt: opt, list: opt.Builtin, from: "builtin"}
	if b, err := os.ReadFile(c.file()); err == nil {
		if l, err := open(b, opt.Prove); err == nil {
			c.list, c.from = l, "list"
		}
	}
	return c
}

func (c *Client) file() string { return filepath.Join(c.opt.DataDir, File) }

// View is what the page shows.
type View struct {
	From    string    `json:"from"`
	Made    int64     `json:"made,omitempty"` // unix time in ms
	Problem string    `json:"problem,omitempty"`
	Plugins []Listing `json:"plugins"`
}

func (c *Client) View() View {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := View{From: c.from, Made: c.list.Made * 1000, Plugins: append([]Listing{}, c.list.Plugins...)}
	if c.from == "github" {
		v.Made = c.looked.UnixMilli()
		v.Plugins = slices.DeleteFunc(v.Plugins, func(l Listing) bool { return l.Repo != Ours })
		for _, x := range c.direct {
			if c.list.Why(x.Address().String(), "") == nil {
				v.Plugins = append(v.Plugins, x)
			}
		}
	}
	if c.err != nil {
		v.Problem = c.err.Error()
	}
	return v
}

// Find gives the listing with this key.
func (c *Client) Find(key string) (Listing, bool) {
	for _, x := range c.View().Plugins {
		if x.Key() == key {
			return x, true
		}
	}
	return Listing{}, false
}

// Why says why a plugin from this address was withdrawn, or nothing.
func (c *Client) Why(from, commit string) Text {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.list.Why(from, commit)
}

// Refresh reads the list again unless that was just done.
func (c *Client) Refresh(ctx context.Context, now bool) {
	c.work.Lock()
	defer c.work.Unlock()
	c.mu.Lock()
	fresh := !now && time.Since(c.looked) < keep && c.err == nil
	made := c.list.Made
	c.mu.Unlock()
	if fresh {
		return
	}
	l, b, err := c.read(ctx, made)
	if err != nil {
		c.opt.Log("market: " + err.Error())
	}
	c.mu.Lock()
	if l != nil {
		c.list, c.from, c.direct = l, "list", nil
	}
	old := time.Since(time.Unix(c.list.Made, 0)) > stale
	c.mu.Unlock()
	if l != nil {
		if err := os.WriteFile(c.file()+".tmp", b, 0o600); err == nil {
			os.Rename(c.file()+".tmp", c.file())
		}
	}
	if err != nil && old { // no list worth showing, so ask GitHub what is there
		var d []Listing
		if d, err = Direct(ctx); err == nil {
			c.mu.Lock()
			c.direct, c.from = d, "github"
			c.mu.Unlock()
		} else {
			c.opt.Log("market: " + err.Error())
		}
	} else if !old {
		err = nil // what is shown is good enough
	}
	c.mu.Lock()
	c.looked, c.err = time.Now(), err
	c.mu.Unlock()
}

// read takes the newest list that it can get. Where it comes from does not
// matter, since only our workflow can have made it.
func (c *Client) read(ctx context.Context, made int64) (*List, []byte, error) {
	at := Raw + "/" + Ours + "/" + Branch + "/" + File
	cdn := CDN + "/gh/" + Ours + "@" + Branch + "/" + File
	s := dial.Get()
	from := []string{at, cdn}
	if s.China {
		from = []string{cdn, at}
	}
	if s.Prefix != "" {
		from = append([]string{s.Prefix + at}, from...)
	}
	var errs []error
	for _, u := range from {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		b, err := get(ctx, u, "", most)
		cancel()
		if err == nil {
			var l *List
			if l, err = open(b, c.opt.Prove); err == nil && l.Made < made {
				err = errors.New("an older list than the one that is here")
			}
			if err == nil {
				return l, b, nil
			}
		}
		errs = append(errs, err)
	}
	return nil, nil, errors.Join(errs...)
}
