package keep

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type box struct {
	*testing.T
	dir, folder string
	s           *Store
}

func open(t *testing.T, l Limits) *box {
	b := &box{T: t, dir: t.TempDir(), folder: t.TempDir()}
	b.again(l)
	return b
}
func (b *box) again(l Limits) {
	s, err := Open(b.dir, b.folder, l)
	if err != nil {
		b.Fatal(err)
	}
	b.s = s
}

var tick = time.Now().Add(-time.Hour)

func (b *box) write(name, text string) {
	p := filepath.Join(b.folder, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		b.Fatal(err)
	}
	tick = tick.Add(time.Second)
	os.Chtimes(p, tick, tick)
}
func (b *box) read(name string) string {
	t, _ := os.ReadFile(filepath.Join(b.folder, name))
	return string(t)
}
func (b *box) look() Look {
	b.Helper()
	l, err := b.s.Look()
	if err != nil {
		b.Fatal(err)
	}
	return l
}
func (b *box) entries(want ...string) []Entry {
	b.Helper()
	l := b.s.View(100).Entries
	var got []string
	for _, e := range l {
		got = append(got, e.Kind+" "+e.Path)
	}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		b.Fatalf("entries %q, want %q", got, want)
	}
	return l
}

func roomy() Limits { l := Usual; l.Spare = 0; return l }

func TestRestore(t *testing.T) {
	b := open(t, roomy())
	b.write("a.blend", "one")
	b.write("tex/wood.png", "wood")
	if l := b.look(); len(l.Fresh) != 3 || l.Skipped != 0 {
		t.Fatal(l)
	}
	b.entries()
	if l := b.look(); len(l.Fresh) != 0 {
		t.Fatal(l)
	}
	b.write("a.blend", "two")
	os.RemoveAll(filepath.Join(b.folder, "tex"))
	b.look()
	e := b.entries("deleted tex/wood.png", "changed a.blend")
	b.again(roomy()) // and after a restart
	if err := b.s.Restore(e[0].ID); err != nil || b.read("tex/wood.png") != "wood" {
		t.Fatal(err, b.read("tex/wood.png"))
	}
	if err := b.s.Restore(e[1].ID); err != nil || b.read("a.blend") != "one" {
		t.Fatal(err, b.read("a.blend"))
	}
	// What restoring replaced can be had back as well.
	e = b.entries("changed a.blend", "deleted tex/wood.png", "changed a.blend")
	if err := b.s.Restore(e[0].ID); err != nil || b.read("a.blend") != "two" {
		t.Fatal(err, b.read("a.blend"))
	}
	if err := b.s.Restore("nothing"); err == nil {
		t.Fatal("restored nothing")
	}
	l, _ := os.ReadDir(b.folder)
	if len(l) != 2 {
		t.Error("something was left in the folder:", l)
	}
}

func TestUnseen(t *testing.T) { // changed since the last look, so the look in Restore has to catch it
	b := open(t, roomy())
	b.write("a", "one")
	b.look()
	b.write("a", "two")
	b.look()
	id := b.entries("changed a")[0].ID
	b.write("a", "three")
	if err := b.s.Restore(id); err != nil || b.read("a") != "one" {
		t.Fatal(err, b.read("a"))
	}
	e := b.entries("changed a", "changed a", "changed a")
	if err := b.s.Restore(e[0].ID); err != nil || b.read("a") != "three" {
		t.Fatal(err, b.read("a"))
	}
}

func TestMoved(t *testing.T) {
	b := open(t, roomy())
	b.write("a", "one")
	b.look()
	os.Rename(filepath.Join(b.folder, "a"), filepath.Join(b.folder, "b"))
	b.look()
	if e := b.entries("moved a"); e[0].To != "b" {
		t.Fatal(e)
	}
	if n := len(b.s.objects); n != 1 {
		t.Error("the same content is there", n, "times")
	}
}

func TestLimits(t *testing.T) {
	b := open(t, Limits{File: 10, Total: 25, Age: time.Hour})
	b.write("big", strings.Repeat("x", 11))
	b.write("a", "0123456789")
	if l := b.look(); l.Skipped != 1 {
		t.Fatal(l)
	}
	for _, s := range []string{"1111111111", "2222222222", "3333333333", "4444444444"} {
		b.write("a", s)
		b.look()
	}
	v := b.s.View(100)
	if v.Used > 25 || len(v.Entries) != 1 || v.Skipped != 1 {
		t.Fatalf("%+v", v)
	}
	if err := b.s.Restore(v.Entries[0].ID); err != nil || b.read("a") != "3333333333" {
		t.Fatal(err, b.read("a"))
	}
	b.write("b", "bbbbbbbbbb")
	b.write("c", "cccccccccc")
	if l := b.look(); l.Skipped != 2 { // no room for one of them; the files themselves come first
		t.Fatal(l)
	}
	if v := b.s.View(100); v.Used > 25 {
		t.Fatal(v.Used)
	}
	b.s.limits.Age = -time.Hour
	b.write("a", "5555555555")
	b.look()
	b.entries()
}

func TestLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need a right of their own there")
	}
	b := open(t, roomy())
	away := t.TempDir()
	os.WriteFile(filepath.Join(away, "f"), []byte("away"), 0o644)
	b.write("sub/f", "mine")
	b.look()
	os.Remove(filepath.Join(b.folder, "sub/f"))
	b.look()
	id := b.entries("deleted sub/f")[0].ID
	os.RemoveAll(filepath.Join(b.folder, "sub"))
	os.Symlink(away, filepath.Join(b.folder, "sub"))
	if err := b.s.Restore(id); err == nil {
		t.Error("it wrote through a link")
	}
	if x, _ := os.ReadFile(filepath.Join(away, "f")); string(x) != "away" {
		t.Error("it changed a file elsewhere")
	}
}
