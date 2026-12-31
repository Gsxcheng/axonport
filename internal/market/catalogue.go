package market

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/plugin"
	"hub.local/internal/update"
)

// The catalogue is what other people have put into the official MCP Registry,
// as far as it can be started here: servers that npx or uvx fetch. Its makers
// ask programs not to read the registry itself, but a marketplace that collects
// from it now and then. So a workflow of ours does that once a day, turns each
// entry into a plugin, and signs the result like the list of the market. Nobody
// has looked at any of them. What is in the registry is public domain (CC0).
const (
	CatalogueBranch   = "catalogue"
	CatalogueFile     = "catalogue.json"
	catalogueWorkflow = "catalogue.yml"
	catalogueMost     = 64 << 20  // bytes of the file as it is sent
	catalogueWhole    = 256 << 20 // and unpacked
	catalogueKeep     = 24 * time.Hour
	fewest            = 5000 // less than this means that the registry did not answer as it should
)

// replaced by tests
var (
	Registry = "https://registry.modelcontextprotocol.io"
	NPM      = "https://registry.npmjs.org"
	PyPI     = "https://pypi.org"
)

// Catalogue is what the workflow writes.
type Catalogue struct {
	Schema  int     `json:"schema"`
	Made    int64   `json:"made"`
	Servers []Entry `json:"servers"`
}

// Entry is one server.
type Entry struct {
	Name    string          `json:"name"` // in the registry
	Kind    string          `json:"kind"` // npm or pypi
	Package string          `json:"package"`
	Updated string          `json:"updated"`           // day
	Stars   *int            `json:"stars,omitempty"`   // of Home; nil when unknown
	Weekly  *int            `json:"weekly,omitempty"`  // downloads in the last week, the same
	Account int64           `json:"account,omitempty"` // number of the GitHub account, where Home is sure
	Shelf   string          `json:"shelf,omitempty"`   // one of Kinds
	Plugin  plugin.Manifest `json:"plugin"`
}

func (e *Entry) tidy() bool {
	l := Listing{Repo: "a/b", Plugin: e.Plugin}
	if !l.tidy() || e.Name == "" || line(e.Name, 200) != e.Name || !slices.Contains([]string{"npm", "pypi"}, e.Kind) {
		return false
	}
	for i, s := range l.Plugin.Settings {
		for k, v := range s.Hint {
			s.Hint[k] = line(v, 240)
		}
		l.Plugin.Settings[i] = s
	}
	if e.Plugin = l.Plugin; !slices.Contains(Kinds, e.Shelf) {
		e.Shelf = Kind(&e.Plugin)
	}
	return true
}

// Collect reads the whole registry and keeps what can be started here. taken
// out are the servers whose repository our own book has withdrawn.
func Collect(ctx context.Context, token string, withdrawn []Withdrawn, log func(string)) (*Catalogue, error) {
	c := &Catalogue{Schema: schema}
	all, cursor := 0, ""
	for {
		q := url.Values{"limit": {"100"}, "version": {"latest"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		b, err := patient(ctx, Registry+"/v0.1/servers?"+q.Encode())
		if err != nil {
			return nil, err
		}
		var page struct {
			Servers []struct {
				Server json.RawMessage `json:"server"`
				Meta   struct {
					Official struct {
						Status  string    `json:"status"`
						Updated time.Time `json:"updatedAt"`
					} `json:"io.modelcontextprotocol.registry/official"`
				} `json:"_meta"`
			} `json:"servers"`
			Metadata struct {
				Next string `json:"nextCursor"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal(b, &page); err != nil {
			return nil, err
		}
		for _, x := range page.Servers {
			all++
			var r plugin.Registered
			if x.Meta.Official.Status != "active" || json.Unmarshal(x.Server, &r) != nil || gone(r, withdrawn) {
				continue
			}
			m, p, err := plugin.FromRegistry(r)
			if err != nil {
				continue
			}
			e := Entry{Name: r.Name, Kind: p.Kind, Package: p.ID, Updated: x.Meta.Official.Updated.UTC().Format(time.DateOnly), Plugin: *m}
			if e.tidy() {
				c.Servers = append(c.Servers, e)
			}
		}
		if len(page.Servers) == 0 || page.Metadata.Next == "" || page.Metadata.Next == cursor {
			break
		}
		cursor = page.Metadata.Next
	}
	slices.SortFunc(c.Servers, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	log(fmt.Sprintf("%d servers, %d of them can be started here", all, len(c.Servers)))
	if token != "" { // without one this is a test, or only a look
		c.star(ctx, token, log)
		c.count(ctx, log)
	}
	return c, nil
}

// patient asks again a few times, since one page that is missing would spoil
// the whole.
func patient(ctx context.Context, address string) (b []byte, err error) {
	for i := range 4 {
		if b, err = get(ctx, address, "", 32<<20); err == nil || errors.Is(err, errMissing) {
			return b, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(i+1) * pause):
		}
	}
	return nil, err
}

var pause = 5 * time.Second // changed by tests

func gone(r plugin.Registered, withdrawn []Withdrawn) bool {
	repo, _, ok := Split(r.Repository.URL)
	return ok && slices.ContainsFunc(withdrawn, func(w Withdrawn) bool { return strings.EqualFold(w.Repo, repo) })
}

// Pack makes the text that gets a proof.
func (c *Catalogue) Pack() ([]byte, error) {
	if len(c.Servers) < fewest {
		return nil, fmt.Errorf("only %d servers, that cannot be all", len(c.Servers))
	}
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err := errors.Join(json.NewEncoder(z).Encode(c), z.Close()); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// packed is what is on the branch.
type packed struct {
	List  []byte          `json:"list"`
	Proof json.RawMessage `json:"proof"`
}

func SealCatalogue(list, proof []byte) ([]byte, error) { return json.Marshal(packed{list, proof}) }

// OpenCatalogue refuses a file that our workflow did not make.
func OpenCatalogue(b []byte) (*Catalogue, error) { return openCatalogue(b, update.Prove) }

func openCatalogue(b []byte, prove func(proof []byte, sum, workflow, ref string) error) (*Catalogue, error) {
	var f packed
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, errors.New("this is no catalogue: " + err.Error())
	}
	if err := prove(f.Proof, fmt.Sprintf("%x", sha256.Sum256(f.List)), catalogueWorkflow, ref); err != nil {
		return nil, fmt.Errorf("the catalogue is not from our repository: %w", err)
	}
	z, err := gzip.NewReader(bytes.NewReader(f.List))
	if err != nil {
		return nil, err
	}
	var c Catalogue
	if err := json.NewDecoder(io.LimitReader(z, catalogueWhole)).Decode(&c); err != nil {
		return nil, err
	}
	if c.Schema != schema || c.Made <= 0 {
		return nil, errors.New("the catalogue is for another version of this program")
	}
	good := c.Servers[:0]
	for _, e := range c.Servers {
		if e.tidy() {
			good = append(good, e)
		}
	}
	c.Servers = good
	return &c, nil
}

// Shelf holds the catalogue for this program. It is large, so it is read when
// somebody searches, and forgotten when nobody has for a while.
type Shelf struct {
	opt Options

	work   sync.Mutex // one read at a time
	mu     sync.Mutex
	c      *Catalogue
	looked time.Time
	rest   *time.Timer
}

const restAfter = 10 * time.Minute

func NewShelf(opt Options) *Shelf {
	if opt.Prove == nil {
		opt.Prove = update.Prove
	}
	return &Shelf{opt: opt}
}

func (s *Shelf) file() string { return filepath.Join(s.opt.DataDir, CatalogueFile) }

func (s *Shelf) keep(c *Catalogue) *Catalogue {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c = c; s.rest != nil {
		s.rest.Stop()
	}
	s.rest = time.AfterFunc(restAfter, func() { s.mu.Lock(); s.c = nil; s.mu.Unlock() })
	return c
}

// Get gives the catalogue, and brings a newer one when that is due.
func (s *Shelf) Get(ctx context.Context) (*Catalogue, error) {
	s.work.Lock()
	defer s.work.Unlock()
	c := s.here()
	s.mu.Lock()
	looked := s.looked
	s.mu.Unlock()
	if c != nil && (time.Since(time.Unix(c.Made, 0)) < catalogueKeep+6*time.Hour || time.Since(looked) < time.Hour) {
		return s.keep(c), nil
	}
	made := int64(0)
	if c != nil {
		made = c.Made
	}
	next, b, err := s.fetch(ctx, made)
	s.mu.Lock()
	s.looked = time.Now()
	s.mu.Unlock()
	if err != nil {
		s.opt.Log("catalogue: " + err.Error())
		if c == nil {
			return nil, plugin.NewProblem("官方 MCP 目录这会儿拿不到，过一会儿再试。上面的插件照常能装。",
				"The catalogue cannot be read at the moment. Try again later; the plugins above can be installed as usual.")
		}
		return s.keep(c), nil
	}
	if err := os.WriteFile(s.file()+".tmp", b, 0o600); err == nil {
		os.Rename(s.file()+".tmp", s.file())
	}
	return s.keep(next), nil
}

// Here gives the catalogue only if it is on this computer.
func (s *Shelf) Here() *Catalogue {
	if !s.work.TryLock() { // somebody is fetching it
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.c
	}
	defer s.work.Unlock()
	c := s.here()
	if c != nil {
		s.keep(c)
	}
	return c
}

func (s *Shelf) here() *Catalogue {
	s.mu.Lock()
	c := s.c
	s.mu.Unlock()
	if c != nil {
		return c
	}
	b, err := os.ReadFile(s.file())
	if err != nil {
		return nil
	}
	if c, err = openCatalogue(b, s.opt.Prove); err != nil {
		s.opt.Log("catalogue: " + err.Error())
		return nil
	}
	return c
}

func (s *Shelf) fetch(ctx context.Context, made int64) (*Catalogue, []byte, error) {
	var errs []error
	for _, u := range places(CatalogueBranch, CatalogueFile) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		b, err := get(ctx, u, "", catalogueMost)
		cancel()
		if err == nil {
			var c *Catalogue
			if c, err = openCatalogue(b, s.opt.Prove); err == nil && c.Made < made {
				err = errors.New("an older catalogue than the one that is here")
			}
			if err == nil {
				return c, b, nil
			}
		}
		errs = append(errs, err)
	}
	return nil, nil, errors.Join(errs...)
}

// Known says how many servers have their stars and their downloads.
func (c *Catalogue) Known() (stars, weekly int) {
	for _, e := range c.Servers {
		if e.Stars != nil {
			stars++
		}
		if e.Weekly != nil {
			weekly++
		}
	}
	return
}

// Find gives the server with this name.
func (c *Catalogue) Find(name string) (Entry, bool) {
	i, ok := slices.BinarySearchFunc(c.Servers, name, func(e Entry, n string) int { return strings.Compare(e.Name, n) })
	if !ok {
		return Entry{}, false
	}
	return c.Servers[i], true
}

const (
	shownMost  = 40
	perAccount = 3 // before others had their turn: some accounts hold thousands
)

// Search gives the servers that hold every word, the best first, and how many
// there are.
func (c *Catalogue) Search(asked string) ([]Entry, int) {
	words := Words(asked)
	if len(words) == 0 {
		return nil, 0
	}
	type hit struct {
		*Entry
		points int
	}
	var hits []hit
	for i := range c.Servers {
		e := &c.Servers[i]
		if n := e.points(words); n > 0 {
			hits = append(hits, hit{e, n})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		return cmp.Or(b.points-a.points, b.stars()-a.stars(), strings.Compare(b.Updated, a.Updated))
	})
	var first, later []Entry
	from := map[string]int{}
	for _, h := range hits {
		if who := h.Plugin.Author; from[who] < perAccount {
			from[who]++
			first = append(first, *h.Entry)
		} else if len(later) < shownMost {
			later = append(later, *h.Entry)
		}
	}
	out := append(first, later...)
	return out[:min(len(out), shownMost)], len(hits)
}

func (e *Entry) stars() int {
	if e.Stars == nil {
		return 0
	}
	return *e.Stars
}

// Words are what a search is for.
func Words(asked string) []string { return strings.Fields(strings.ToLower(asked)) }

// Points says how well an entry fits, 0 when a word is missing.
func (e *Entry) Points(words []string) int { return e.points(words) }

// points says how well an entry fits, 0 when a word is missing.
func (e *Entry) points(words []string) int {
	_, name, _ := strings.Cut(strings.ToLower(e.Name), "/")
	title := strings.ToLower(e.Plugin.Name)
	about := strings.ToLower(e.Package + " " + e.Plugin.Author)
	for _, t := range e.Plugin.Description {
		about += " " + strings.ToLower(t)
	}
	sum := 0
	for _, w := range words {
		switch {
		case whole(name, w):
			sum += 8
		case whole(title, w):
			sum += 6
		case strings.Contains(name, w) || strings.Contains(title, w):
			sum += 4
		case whole(about, w):
			sum += 2
		case strings.Contains(about, w):
			sum++
		default:
			return 0
		}
	}
	return sum
}

// whole says whether w stands in s as a word of its own.
func whole(s, w string) bool {
	letter := func(i int) bool {
		return i >= 0 && i < len(s) && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= '0' && s[i] <= '9' || s[i] >= 0x80)
	}
	for at := 0; ; {
		i := strings.Index(s[at:], w)
		if i < 0 {
			return false
		}
		if i += at; !letter(i-1) && !letter(i+len(w)) {
			return true
		}
		at = i + 1
	}
}

// Page is where people can read about the package itself.
func (e Entry) Page() string {
	if e.Kind == "pypi" {
		return "https://pypi.org/project/" + e.Package + "/" + e.Plugin.Version + "/"
	}
	return "https://www.npmjs.com/package/" + e.Package + "/v/" + e.Plugin.Version
}

// License asks where the package lies what license its author gives, which the
// registry does not know. It fails when that version is not there any more.
func (e Entry) License(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	at := NPM + "/" + strings.Replace(e.Package, "/", "%2F", 1) + "/" + url.PathEscape(e.Plugin.Version)
	if e.Kind == "pypi" {
		at = PyPI + "/pypi/" + e.Package + "/" + url.PathEscape(e.Plugin.Version) + "/json"
	}
	b, err := get(ctx, at, "", 32<<20)
	if errors.Is(err, errMissing) {
		return "", plugin.NewProblem("这个版本已经被作者撤下，装不了了。", "Its author has taken this version back, so it cannot be installed.")
	}
	if err != nil {
		return "", nil // the page says that none is given; installing may still work
	}
	var d struct {
		License any `json:"license"`
		Info    struct {
			Expression  string   `json:"license_expression"`
			License     string   `json:"license"`
			Classifiers []string `json:"classifiers"`
		} `json:"info"`
	}
	if json.Unmarshal(b, &d) != nil {
		return "", nil
	}
	if s, ok := d.License.(string); ok {
		return line(s, 60), nil
	}
	if s := d.Info.Expression; s != "" {
		return line(s, 60), nil
	}
	if s := strings.TrimSpace(d.Info.License); s != "" && len(s) <= 60 { // some put the whole text there
		return line(s, 60), nil
	}
	for _, c := range d.Info.Classifiers {
		if rest, ok := strings.CutPrefix(c, "License :: "); ok {
			return line(strings.TrimPrefix(rest, "OSI Approved :: "), 60), nil
		}
	}
	return "", nil
}

// places are where a file of one of our branches can be had.
func places(branch, file string) []string {
	at := Raw + "/" + Ours + "/" + branch + "/" + file
	cdn := CDN + "/gh/" + Ours + "@" + branch + "/" + file
	s := dial.Get()
	from := []string{at, cdn}
	if s.China {
		from = []string{cdn, at}
	}
	if s.Prefix != "" {
		from = append([]string{s.Prefix + at}, from...)
	}
	return from
}
