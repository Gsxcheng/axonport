package blender

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func put(t *testing.T, p ...string) string {
	t.Helper()
	f := filepath.Join(p...)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(filepath.Base(f)), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSettings(t *testing.T) {
	d, app := t.TempDir(), t.TempDir()
	exe := put(t, d, "blender.exe")
	if Is(exe) {
		t.Error("a file of that name alone is no Blender")
	}
	put(t, d, "4.10", "x")
	put(t, d, "4.9", "x")
	put(t, d, "5.notes", "x")
	if v := Version(exe); v != "4.10" || !Is(exe) || Is(filepath.Join(d, "4.9", "x")) {
		t.Error(v)
	}
	if s := Settings(exe, app); s != "" {
		t.Error("settings that are not there:", s)
	}
	put(t, app, "Blender Foundation", "Blender", "4.10", "config", "userpref.blend")
	if s := Settings(exe, app); s != filepath.Join(app, "Blender Foundation", "Blender", "4.10") {
		t.Error(s)
	}
	put(t, d, "portable", "config", "userpref.blend")
	if s := Settings(exe, app); s != filepath.Join(d, "portable") {
		t.Error(s)
	}
}

func TestCopy(t *testing.T) {
	from, to, work := t.TempDir(), t.TempDir(), t.TempDir()
	put(t, from, "config", "userpref.blend")
	put(t, from, "scripts", "addons", "a.py")
	put(t, from, "scripts", "addons", "__pycache__", "a.pyc")
	put(t, from, "cache", "big")
	put(t, work, "sub", "mine.py")
	if err := os.Symlink(work, filepath.Join(from, "scripts", "addons", "mine")); err == nil {
		os.Symlink(from, filepath.Join(work, "round")) // back into itself
		defer func() {
			if _, err := os.Stat(filepath.Join(to, "scripts", "addons", "mine", "sub", "mine.py")); err != nil {
				t.Error("a linked add-on is left out:", err)
			}
		}()
	}
	if err := Copy(from, to); err != nil {
		t.Fatal(err)
	}
	for f, want := range map[string]bool{"config/userpref.blend": true, "scripts/addons/a.py": true, "scripts/addons/__pycache__": false, "cache": false} {
		if _, err := os.Stat(filepath.Join(to, filepath.FromSlash(f))); (err == nil) != want {
			t.Error(f, err)
		}
	}
}

func TestScenes(t *testing.T) {
	d := t.TempDir()
	old, now := put(t, d, "old.blend"), put(t, d, "a", "b", "New.BLEND")
	put(t, d, "old.blend1")
	put(t, d, ".hidden", "x.blend")
	put(t, d, "1", "2", "3", "4", "deep.blend")
	os.Chtimes(old, time.Now(), time.Now().Add(-time.Hour))
	_ = now
	if l := Scenes(d, 9); !reflect.DeepEqual(l, []string{"a/b/New.BLEND", "old.blend"}) {
		t.Error(l)
	}
	if l := Scenes(d, 1); len(l) != 1 {
		t.Error(l)
	}
	if l := Scenes(filepath.Join(d, "none"), 1); l == nil || len(l) != 0 {
		t.Error(l)
	}
}
