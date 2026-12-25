// Package keep keeps what was in a folder before it was changed or deleted, so
// that the user can have it back.
//
// It looks at the folder before every call. A file that is new or has changed
// is copied, and a file that is gone, or that was replaced, becomes an entry
// that the user can restore. What changes twice between two looks is kept only
// as it was at the looks.
package keep

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Limits struct {
	File  int64         // a larger file is not kept
	Total int64         // of all copies; the oldest entries go first
	Spare int64         // what has to stay free on the drive
	Age   time.Duration // of an entry
}

var Usual = Limits{File: 4 << 30, Total: 20 << 30, Spare: 5 << 30, Age: 30 * 24 * time.Hour}

// Entry is one version of a file that is no longer there.
type Entry struct {
	ID   string `json:"id"`
	Time int64  `json:"time"` // when it was found gone or changed, unix ms
	Path string `json:"path"` // in the folder, with /
	Kind string `json:"kind"` // changed, deleted, moved
	To   string `json:"to,omitempty"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"` // when that version was written, unix ms
	Sum  string `json:"sum"`
}

type file struct {
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`           // unix ns
	Sum  string `json:"sum,omitempty"` // empty when it is not kept
	Dir  bool   `json:"dir,omitempty"`
}

type state struct {
	Folder  string          `json:"folder"`
	Files   map[string]file `json:"files"`
	Entries []Entry         `json:"entries"` // oldest first
}

type Store struct {
	dir, folder string
	limits      Limits
	mu          sync.Mutex
	st          state
	objects     map[string]int64 // copies, by sum
	used        int64
}

// Look is what one look at the folder found.
type Look struct {
	Fresh   []string // files and folders that were not there at the look before
	Skipped int      // files that are too large to keep, or for which there is no room
}

// Open uses dir for the copies of folder.
func Open(dir, folder string, l Limits) (*Store, error) {
	s := &Store{dir: dir, folder: folder, limits: l, objects: map[string]int64{}}
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o700); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err == nil {
		err = json.Unmarshal(b, &s.st)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("the list of copies: %w", err)
	}
	if s.st.Files == nil {
		s.st = state{Folder: folder, Files: map[string]file{}}
	}
	l2, err := os.ReadDir(filepath.Join(dir, "files"))
	if err != nil {
		return nil, err
	}
	for _, e := range l2 {
		if i, err := e.Info(); err == nil && len(e.Name()) == 2*sha256.Size {
			s.objects[e.Name()] = i.Size()
			s.used += i.Size()
		} else if err == nil {
			os.Remove(filepath.Join(dir, "files", e.Name())) // half a copy
		}
	}
	return s, nil
}

func (s *Store) object(sum string) string { return filepath.Join(s.dir, "files", sum) }

func (s *Store) save() error {
	b, err := json.Marshal(s.st)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "state.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "state.json"))
}

// Look brings the copies up to date.
func (s *Store) Look() (Look, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.look()
}

func (s *Store) look() (l Look, err error) {
	// Names are only ever used under the folder: a program in it could swap a
	// folder for a link at any moment.
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return l, err
	}
	defer root.Close()
	now := map[string]file{}
	dirty := false
	var gone []string // those that may just not be readable are not gone
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if p == "." {
			return err
		}
		if err != nil {
			return s.still(now, p)
		}
		old, known := s.st.Files[p]
		if d.IsDir() {
			now[p] = file{Dir: true}
			if !known || !old.Dir {
				l.Fresh, dirty = append(l.Fresh, p), true
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return s.still(now, p)
		}
		if known && !old.Dir && old.Size == i.Size() && old.Mod == i.ModTime().UnixNano() {
			if old.Sum != "" || !s.room(i.Size(), now) {
				now[p] = old
				if old.Sum == "" {
					l.Skipped++
				}
				return nil
			}
		}
		dirty = true
		if !known {
			l.Fresh = append(l.Fresh, p)
		}
		f := file{Size: i.Size(), Mod: i.ModTime().UnixNano()}
		if s.room(i.Size(), now) {
			f.Sum, err = s.copy(root, p)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil && !busy(err) {
				return err
			}
		}
		if f.Sum == "" {
			l.Skipped++
		}
		now[p] = f
		if known && !old.Dir && old.Sum != "" && old.Sum != f.Sum {
			s.enter(p, "changed", "", old)
		}
		return nil
	})
	if err != nil {
		return l, err
	}
	at := map[string]string{} // where contents turned up that were not there before
	for _, p := range l.Fresh {
		if f := now[p]; f.Sum != "" {
			at[f.Sum] = p
		}
	}
	for p, old := range s.st.Files {
		if _, ok := now[p]; !ok {
			dirty = true
			if old.Sum != "" {
				gone = append(gone, p)
			}
		}
	}
	slices.Sort(gone)
	for _, p := range gone {
		old := s.st.Files[p]
		if to := at[old.Sum]; to != "" {
			s.enter(p, "moved", to, old)
		} else {
			s.enter(p, "deleted", "", old)
		}
	}
	s.st.Files = now
	if s.prune() || dirty {
		return l, s.save()
	}
	return l, nil
}

// still keeps what is known about a file, or all under a folder, that cannot
// be read now.
func (s *Store) still(now map[string]file, p string) error {
	for k, f := range s.st.Files {
		if k == p || strings.HasPrefix(k, p+"/") {
			now[k] = f
		}
	}
	return nil
}

func (s *Store) enter(p, kind, to string, old file) {
	s.st.Entries = append(s.st.Entries, Entry{ID: random(), Time: time.Now().UnixMilli(), Path: p, Kind: kind, To: to, Size: old.Size, Mod: old.Mod / 1e6, Sum: old.Sum})
}

func random() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// room says whether a file of that size may be kept. Old entries make way.
func (s *Store) room(size int64, now map[string]file) bool {
	if size > s.limits.File {
		return false
	}
	if free, ok := spare(s.dir); ok && free-size < s.limits.Spare {
		return false
	}
	var current int64
	seen := map[string]bool{}
	if s.used+size > s.limits.Total { // only then does it matter how much is still in use
		count := func(f file) {
			if f.Sum != "" && !seen[f.Sum] {
				seen[f.Sum] = true
				current += f.Size
			}
		}
		for _, f := range now {
			count(f)
		}
		for p, f := range s.st.Files {
			if _, ok := now[p]; !ok { // not looked at yet
				count(f)
			}
		}
	}
	return current+size <= s.limits.Total
}

func (s *Store) copy(root *os.Root, p string) (string, error) {
	in, err := root.Open(filepath.FromSlash(p))
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Join(s.dir, "files"), "new-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(out.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, s.limits.File+1))
	if err := cmp.Or(err, out.Close()); err != nil {
		return "", err
	}
	if n > s.limits.File {
		return "", nil
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if _, ok := s.objects[sum]; ok {
		return sum, nil
	}
	if err := os.Rename(out.Name(), s.object(sum)); err != nil {
		return "", err
	}
	s.objects[sum] = n
	s.used += n
	return sum, nil
}

// prune drops entries that are too old or too many, and copies that nothing
// needs any more.
func (s *Store) prune() (changed bool) {
	drop := func() {
		need := map[string]bool{}
		for _, f := range s.st.Files {
			need[f.Sum] = true
		}
		for _, e := range s.st.Entries {
			need[e.Sum] = true
		}
		for sum, n := range s.objects {
			if !need[sum] && os.Remove(s.object(sum)) == nil {
				delete(s.objects, sum)
				s.used -= n
			}
		}
	}
	before := len(s.st.Entries)
	oldest := time.Now().Add(-s.limits.Age).UnixMilli()
	s.st.Entries = slices.DeleteFunc(s.st.Entries, func(e Entry) bool { return e.Time < oldest })
	drop()
	for s.used > s.limits.Total && len(s.st.Entries) > 0 {
		s.st.Entries = s.st.Entries[1+len(s.st.Entries)/20:]
		drop()
	}
	return len(s.st.Entries) != before
}

// Restore puts a version back where it was. What is there now is kept first.
func (s *Store) Restore(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.look(); err != nil {
		return err
	}
	i := slices.IndexFunc(s.st.Entries, func(e Entry) bool { return e.ID == id })
	if i < 0 {
		return errors.New("this version is no longer kept")
	}
	e := s.st.Entries[i]
	in, err := os.Open(s.object(e.Sum))
	if err != nil {
		return err
	}
	defer in.Close()
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return err
	}
	defer root.Close()
	to := filepath.FromSlash(e.Path)
	if err := root.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	tmp := filepath.FromSlash(path.Join(path.Dir(e.Path), ".axonport-"+random()))
	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), in)
	if err = cmp.Or(err, out.Close()); err == nil && hex.EncodeToString(h.Sum(nil)) != e.Sum {
		err = errors.New("the copy is damaged")
	}
	if err == nil {
		err = root.Rename(tmp, to)
	}
	if err != nil {
		root.Remove(tmp)
		return err
	}
	_, err = s.look()
	return err
}

type View struct {
	Files   int     `json:"files"`
	Skipped int     `json:"skipped"`
	Used    int64   `json:"used"`
	Entries []Entry `json:"entries"` // the newest first
}

func (s *Store) View(most int) View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Used: s.used, Entries: []Entry{}}
	for _, f := range s.st.Files {
		if !f.Dir {
			v.Files++
			if f.Sum == "" {
				v.Skipped++
			}
		}
	}
	for i := len(s.st.Entries) - 1; i >= 0 && len(v.Entries) < most; i-- {
		v.Entries = append(v.Entries, s.st.Entries[i])
	}
	return v
}
