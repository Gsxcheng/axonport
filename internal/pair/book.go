package pair

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Peer is a computer that this one was paired with.
type Peer struct {
	ID     string    `json:"id"` // the start of FP
	Name   string    `json:"name"`
	FP     string    `json:"fp"`
	Addr   string    `json:"addr,omitempty"` // of a helper: where it listens
	System string    `json:"system"`         // windows, macos or linux
	Shell  string    `json:"shell,omitempty"`
	Local  string    `json:"local,omitempty"` // of a helper: the project folder on this computer that files go from and to
	Since  time.Time `json:"since"`
}

// Settings are this computer's as a helper.
type Settings struct {
	On     bool   `json:"on"`
	Port   int    `json:"port"`
	Folder string `json:"folder"`
	Cage   string `json:"cage"` // the identity that its programs get
}

// Book is what is kept about pairing, in one file.
type Book struct {
	file string
	mu   sync.Mutex
	d    struct {
		Helper  Settings `json:"helper"`
		Helpers []Peer   `json:"helpers"` // computers that this one uses
		Mains   []Peer   `json:"mains"`   // computers that use this one
	}
}

const DefaultPort = 9193

func OpenBook(dir string) (*Book, error) {
	b := &Book{file: filepath.Join(dir, "peers.json")}
	raw, err := os.ReadFile(b.file)
	if errors.Is(err, os.ErrNotExist) {
		b.d.Helper.Port = DefaultPort
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &b.d); err != nil {
		return nil, err
	}
	if b.d.Helper.Port == 0 {
		b.d.Helper.Port = DefaultPort
	}
	return b, nil
}

func (b *Book) save() error {
	raw, err := json.MarshalIndent(b.d, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.file), 0o700); err != nil {
		return err
	}
	tmp := b.file + ".new"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.file)
}

func (b *Book) Helper() Settings {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.d.Helper
}

func (b *Book) SetHelper(f func(*Settings)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	f(&b.d.Helper)
	return b.save()
}

func (b *Book) Helpers() []Peer { b.mu.Lock(); defer b.mu.Unlock(); return slices.Clone(b.d.Helpers) }
func (b *Book) Mains() []Peer   { b.mu.Lock(); defer b.mu.Unlock(); return slices.Clone(b.d.Mains) }

func put(l []Peer, p Peer) []Peer {
	l = slices.DeleteFunc(l, func(q Peer) bool { return q.FP == p.FP })
	return append(l, p)
}

func (b *Book) AddHelper(p Peer) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.d.Helpers = put(b.d.Helpers, p)
	return b.save()
}

func (b *Book) AddMain(p Peer) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.d.Mains = put(b.d.Mains, p)
	return b.save()
}

// Forget drops a peer of either kind.
func (b *Book) Forget(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	gone := func(p Peer) bool { return p.ID == id }
	b.d.Helpers = slices.DeleteFunc(b.d.Helpers, gone)
	b.d.Mains = slices.DeleteFunc(b.d.Mains, gone)
	return b.save()
}

func (b *Book) HelperByID(id string) (Peer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := slices.IndexFunc(b.d.Helpers, func(p Peer) bool { return p.ID == id })
	if i < 0 {
		return Peer{}, false
	}
	return b.d.Helpers[i], true
}

func (b *Book) mainByFP(fp string) (Peer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := slices.IndexFunc(b.d.Mains, func(p Peer) bool { return p.FP == fp })
	if i < 0 {
		return Peer{}, false
	}
	return b.d.Mains[i], true
}

// SetLocal changes the project folder that a helper's files go from and to.
func (b *Book) SetLocal(id, dir string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.d.Helpers {
		if b.d.Helpers[i].ID == id {
			b.d.Helpers[i].Local = dir
			return b.save()
		}
	}
	return errors.New("no such computer")
}
