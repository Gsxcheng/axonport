// Package market is the list of plugins that people can install with a click.
//
// Authors keep a plugin in a repository of their own on GitHub and give that the
// topic axonport-plugin. A workflow of our repository looks for the topic every
// hour and writes the list (Build). Programs read the list, check that this
// workflow made it, and ask GitHub themselves when there is no list (Direct).
// Nobody reviews what authors publish. The plugins in our own repository were
// tried by us and say so.
package market

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hub.local/internal/fetch"
	"hub.local/internal/plugin"
	"hub.local/internal/update"
)

const (
	Topic = "axonport-plugin"
	Ours  = "Gsxcheng/axonport"
	// The branch of our repository that holds nothing but the list.
	Branch   = "market"
	File     = "market.json"
	workflow = "market.yml"
	ref      = "refs/heads/main"
	schema   = 1
)

// List is what the workflow writes.
type List struct {
	Schema    int         `json:"schema"`
	Made      int64       `json:"made"` // unix time; an older list never replaces a newer one
	Plugins   []Listing   `json:"plugins"`
	Withdrawn []Withdrawn `json:"withdrawn"`
}

// Listing is one plugin of the market.
type Listing struct {
	Repo    string `json:"repo"`              // owner/name on GitHub
	Path    string `json:"path,omitempty"`    // folder inside
	Commit  string `json:"commit,omitempty"`  // that the rest is from
	Digest  string `json:"digest,omitempty"`  // of the plugin's files at that commit
	Stars   int    `json:"stars,omitempty"`   // of Home; for ours 0 means unknown
	Weekly  *int   `json:"weekly,omitempty"`  // downloads of its package in the last week; nil when unknown
	Account int64  `json:"account,omitempty"` // number of the GitHub account that Home belongs to, for its picture
	Tried   *Tried `json:"tried,omitempty"`   // only for those in our repository
	Builtin bool   `json:"builtin,omitempty"`

	Plugin plugin.Manifest `json:"plugin"`
}

// Tried says what we did with a plugin of our own repository. It is no promise.
type Tried struct {
	Author  string   `json:"author,omitempty"` // of the program, where plugin.json does not say
	Date    string   `json:"date"`
	Systems []string `json:"systems"`
	Note    Text     `json:"note,omitempty"`
}

type Text = plugin.Text

// Withdrawn takes a plugin out of the market and warns those who have it.
type Withdrawn struct {
	Repo    string   `json:"repo"`
	Path    string   `json:"path,omitempty"`    // empty: everything in the repository
	Commits []string `json:"commits,omitempty"` // empty: every version
	Date    string   `json:"date"`
	Why     Text     `json:"why"`
}

// Key names a listing.
func (l Listing) Key() string {
	if l.Path == "" {
		return l.Repo
	}
	return l.Repo + "/" + l.Path
}

// Address is where the plugin comes from, for updates: not tied to a commit.
func (l Listing) Address() fetch.Address { return address(l.Repo, l.Path) }

func address(repo, path string) fetch.Address {
	return fetch.Address{URL: "https://github.com/" + repo, Path: path}
}

// Is says whether a plugin that came from this Git address is the listing.
func (l Listing) Is(from string) bool {
	repo, path, ok := Split(from)
	return ok && strings.EqualFold(repo, l.Repo) && path == l.Path
}

// Split takes a Git address on GitHub apart.
func Split(from string) (repo, path string, ok bool) {
	a, err := fetch.ParseAddress(from)
	if err != nil {
		return "", "", false
	}
	repo, ok = strings.CutPrefix(a.URL, "https://github.com/")
	return repo, a.Path, ok
}

// Why says why a plugin from this address was withdrawn, or nothing.
func (l *List) Why(from, commit string) Text {
	repo, path, ok := Split(from)
	if !ok || l == nil {
		return nil
	}
	for _, w := range l.Withdrawn {
		if w.hits(repo, path, commit) {
			return w.Why
		}
	}
	return nil
}

func (w Withdrawn) hits(repo, path, commit string) bool {
	return strings.EqualFold(w.Repo, repo) && (w.Path == "" || w.Path == path || strings.HasPrefix(path, w.Path+"/")) &&
		(len(w.Commits) == 0 || slices.Contains(w.Commits, commit))
}

// file is what is on the branch: the list as text, and the proof for that text.
type file struct {
	List  string          `json:"list"`
	Proof json.RawMessage `json:"proof"`
}

// Seal puts a list and its proof into one file, so that they always fit.
func Seal(list, proof []byte) ([]byte, error) {
	return json.Marshal(file{string(list), proof})
}

// Open reads such a file and refuses one that our workflow did not make.
func Open(b []byte) (*List, error) { return open(b, update.Prove) }

func open(b []byte, prove func(proof []byte, sum, workflow, ref string) error) (*List, error) {
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, errors.New("this is no list: " + err.Error()) // a page of a mirror, perhaps
	}
	if err := prove(f.Proof, fmt.Sprintf("%x", sha256.Sum256([]byte(f.List))), workflow, ref); err != nil {
		return nil, fmt.Errorf("the list is not from our repository: %w", err)
	}
	var l List
	if err := json.Unmarshal([]byte(f.List), &l); err != nil {
		return nil, err
	}
	if l.Schema != schema || l.Made <= 0 {
		return nil, errors.New("the list is for another version of this program")
	}
	l.Plugins = slices.DeleteFunc(l.Plugins, func(p Listing) bool { return !p.tidy() })
	return &l, nil
}

var (
	repoRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	commitRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})?$`)
)

// tidy cuts what an author wrote down to what a page can show, and says
// whether the listing makes sense. It never touches what would run.
func (l *Listing) tidy() bool {
	m := &l.Plugin
	if !repoRe.MatchString(l.Repo) || strings.HasSuffix(l.Repo, "/..") || strings.HasSuffix(l.Repo, "/.") || !commitRe.MatchString(l.Commit) || m.Validate() != nil {
		return false
	}
	if l.Path != "" && path.Clean("/"+l.Path) != "/"+l.Path {
		return false
	}
	// Only what lies in our repository can carry our word.
	if l.Repo != Ours {
		l.Tried, l.Builtin = nil, false
	}
	m.Name, m.Version, m.License, m.Author = line(m.Name, 60), line(m.Version, 30), line(m.License, 60), line(m.Author, 60)
	for k, v := range m.Description {
		m.Description[k] = line(v, 240)
	}
	if u, err := url.Parse(m.Homepage); err != nil || u.Scheme != "https" || len(m.Homepage) > 300 {
		m.Homepage = ""
	}
	return m.Name != ""
}

// line makes one line of a text, without characters that hide or turn others.
func line(s string, n int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// sort puts ours first and then what many people starred. Ours stay as they are:
// several come from one repository, whose stars are not for each of them.
func (l *List) sort() {
	slices.SortStableFunc(l.Plugins, func(a, b Listing) int {
		if (a.Tried != nil) != (b.Tried != nil) {
			if a.Tried != nil {
				return -1
			}
			return 1
		}
		if a.Tried == nil && a.Stars != b.Stars {
			return b.Stars - a.Stars
		}
		return strings.Compare(strings.ToLower(a.Key()), strings.ToLower(b.Key()))
	})
}

// check is for the workflow and the tests: a list that says too little about a
// withdrawn plugin must not go out.
func (w Withdrawn) check() error {
	if _, err := time.Parse(time.DateOnly, w.Date); err != nil || !repoRe.MatchString(w.Repo) || w.Why["zh"] == "" || w.Why["en"] == "" {
		return fmt.Errorf("withdrawn %s: repo, date (2006-01-02) and why in zh and en are needed", w.Repo)
	}
	for _, c := range w.Commits {
		if c == "" || !commitRe.MatchString(c) {
			return fmt.Errorf("withdrawn %s: %q is no commit", w.Repo, c)
		}
	}
	return nil
}
