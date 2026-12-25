package hub

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"hub.local/internal/cage"
	"hub.local/internal/plugin"
)

// fence plays Windows, with what it would hold written down.
type fence struct {
	mu     sync.Mutex
	who    cage.Port
	open   map[string]bool
	leaks  bool
	starts [][]string
	env    map[string]string
	added  []string
}

func (f *fence) set(w cage.Port) { f.mu.Lock(); f.who = w; f.mu.Unlock() }
func (f *fence) New() cage.ID    { return cage.New() }
func (f *fence) Own() []string   { return nil }
func (f *fence) Fits(d string) error {
	if strings.Contains(d, "stick") {
		return errors.New("no rights there")
	}
	return nil
}
func (f *fence) Open(_ cage.ID, d string) error {
	f.mu.Lock()
	f.open[d] = true
	f.mu.Unlock()
	return nil
}
func (f *fence) Close(_ cage.ID, d string) error {
	f.mu.Lock()
	delete(f.open, d)
	f.mu.Unlock()
	return nil
}
func (f *fence) Add(_ cage.ID, _ string, n []string) error {
	f.mu.Lock()
	f.added = append(f.added, n...)
	f.mu.Unlock()
	return nil
}
func (f *fence) Port(cage.ID, int) (cage.Port, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.who, nil
}
func (f *fence) Start(_ cage.ID, args []string, _ string, env map[string]string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts, f.env, f.who = append(f.starts, args), env, cage.Inside
	return 1, nil
}
func (f *fence) Run(cage.ID, []string, string, map[string]string, time.Duration) (string, int, error) {
	if f.leaks {
		return "writes in C:\\\n", 1, nil
	}
	return `{"sees":["D:\\Documents"]}`, 0, nil
}

func projectRig(t *testing.T) (*rig, *fence, string) {
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(v, home)
	}
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	r := newRig(t)
	f := &fence{open: map[string]bool{}}
	r.h.opt.Fence, r.h.opt.Builtin = f, fstest.MapFS{"blender/" + plugin.ManifestName: &fstest.MapFile{Data: []byte("{}")}}
	r.automatic("blender")
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	os.WriteFile(filepath.Join(dir, "house.blend"), []byte("the original"), 0o644)
	return r, f, dir
}

func (r *rig) idle() *ProjectView {
	r.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if v := r.view("blender").Project; v.Busy == "" {
			return v
		}
	}
	r.Fatal("it is never done")
	return nil
}

func TestProject(t *testing.T) {
	r, f, dir := projectRig(t)
	tok := r.token("blender")
	if v := r.view("blender").Project; v == nil || v.State != "none" {
		t.Fatalf("%+v", v)
	}
	if err := r.h.SetProject("blender", ` "`+dir+`" `); err != nil {
		t.Fatal(err)
	}
	v := r.idle()
	if v.State != "closed" || v.Folder != dir || !slices.Equal(v.Scenes, []string{"house.blend"}) || v.Kept == nil || v.Kept.Files != 1 || len(v.Sees) != 1 || !f.open[dir] || v.Problem != nil {
		t.Fatalf("%+v", v)
	}
	r.wait("blender", Running)

	remove := "import os\nos.remove(r'" + filepath.Join(dir, "house.blend") + "')"
	hidden := "exec(open(r'" + filepath.Join(dir, "x.py") + "').read())"
	deny := func(code, tip string) {
		t.Helper()
		res := r.later("blender", tok, call(1, "danger_delete", code))
		a := r.asked()
		if (a.Tip != nil) != (tip != "") {
			t.Errorf("tip %v for %q", a.Tip, code)
		}
		r.h.Answer(a.ID, Deny)
		if b := <-res; !strings.Contains(b, "refused") {
			t.Error(b)
		}
	}
	ok := func(code string) {
		t.Helper()
		if _, b := r.post("/blender/mcp", tok, call(2, "danger_delete", code)); strings.Contains(b, "refused") || strings.Contains(b, "isError") {
			t.Errorf("%q: %s", code, b)
		}
		if d := r.h.Calls()[0].Decision; d != "folder" {
			t.Errorf("%q was decided by %s", code, d)
		}
	}
	// A Blender that was not started there is asked about as before.
	for _, who := range []cage.Port{cage.Others, cage.Free} {
		f.set(who)
		deny(remove, "tip")
	}
	// In the folder nothing is asked but what Windows does not hold.
	f.set(cage.Inside)
	ok(remove)
	ok(hidden)
	ok("import subprocess\nsubprocess.run(['x'])")
	deny("import urllib.request\nurllib.request.urlopen('https://example.com/x')", "")
	deny("import os\nos.remove('x')\nimport urllib.request\nurllib.request.urlopen('https://example.com/x')", "")
	// The level that the user chose still counts.
	r.h.SetAccess("blender", "danger_delete", plugin.Ask)
	deny("x = 1", "")
	r.h.SetAccess("blender", "danger_delete", "")

	// What a call destroys can be had back.
	os.WriteFile(filepath.Join(dir, "house.blend"), []byte("spoilt"), 0o644)
	os.WriteFile(filepath.Join(dir, "moved in.png"), nil, 0o644)
	ok(remove)
	if !slices.Contains(f.added, "moved in.png") {
		t.Error("a file that was moved in is not open to Blender:", f.added)
	}
	k := r.view("blender").Project.Kept
	if len(k.Entries) != 1 || k.Entries[0].Path != "house.blend" {
		t.Fatalf("%+v", k)
	}
	if err := r.h.Restore("blender", k.Entries[0].ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "house.blend")); string(b) != "the original" {
		t.Error(string(b))
	}

	// The folder cannot go while Blender works in it.
	if r.h.SetProject("blender", "") == nil || r.h.Remove("blender") == nil {
		t.Error("the folder was let go under an open Blender")
	}
	f.set(cage.Free)
	if err := r.h.SetProject("blender", ""); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); v.State != "none" || f.open[dir] {
		t.Errorf("%+v %v", v, f.open)
	}
	f.set(cage.Inside)
	deny(remove, "")
}

func TestProjectThatDoesNotHold(t *testing.T) {
	r, f, dir := projectRig(t)
	f.leaks = true
	if err := r.h.SetProject("blender", dir); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); v.State != "none" || v.Problem == nil || f.open[dir] || r.h.store.Plugin("blender").Project != nil {
		t.Errorf("%+v %v", v, f.open)
	}
}

func TestProjectFolders(t *testing.T) {
	r, _, dir := projectRig(t)
	home, _ := os.UserHomeDir()
	stick := filepath.Join(dir, "stick")
	for _, d := range []string{stick, filepath.Join(home, "Desktop", "house"), filepath.Join(home, "AppData", "x")} {
		os.MkdirAll(d, 0o755)
	}
	exe, _ := os.Executable()
	for _, d := range []string{"house", filepath.Join(dir, "missing"), filepath.Join(dir, "house.blend"), filepath.VolumeName(dir) + string(filepath.Separator), home, filepath.Dir(home),
		filepath.Join(home, "Desktop"), filepath.Join(home, "AppData", "x"), r.h.opt.DataDir, filepath.Join(r.h.opt.DataDir, "logs"), r.dir, r.h.opt.PluginsDir, filepath.Dir(exe), stick} {
		var p *plugin.Problem
		if err := r.h.SetProject("blender", d); !errors.As(err, &p) {
			t.Errorf("%s: %v", d, err)
		}
	}
	if _, err := r.h.fit(filepath.Join(home, "Desktop", "house")); err != nil {
		t.Error(err)
	}
	r.automatic("other")
	if r.view("other").Project != nil || r.h.SetProject("other", dir) == nil {
		t.Error("another plugin has a project folder")
	}
}

func TestOpenProject(t *testing.T) {
	r, f, dir := projectRig(t)
	bl := filepath.Join(t.TempDir(), "blender.exe")
	os.WriteFile(bl, nil, 0o755)
	os.Mkdir(filepath.Join(filepath.Dir(bl), "5.2"), 0o755)
	mine := filepath.Join(os.Getenv("APPDATA"), "Blender Foundation", "Blender", "5.2", "config")
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "userpref.blend"), []byte("mine"), 0o644)
	if r.h.OpenProject("blender", "") == nil {
		t.Error("opened without a folder")
	}
	r.h.SetProject("blender", dir)
	r.idle()
	r.h.store.Update("blender", func(c *PluginConfig) { c.Project.Program = bl })
	for _, n := range []string{"../house.blend", "gone.blend", "/etc/passwd"} {
		if r.h.OpenProject("blender", n) == nil {
			t.Error("opened", n)
		}
	}
	f.set(cage.Others)
	if r.h.OpenProject("blender", "") == nil {
		t.Error("opened beside another Blender")
	}
	f.set(cage.Free)
	for i := range 2 {
		if err := r.h.OpenProject("blender", "house.blend"); err != nil {
			t.Fatal(err)
		}
		if v := r.idle(); v.State != "open" || v.Problem != nil {
			t.Fatalf("%+v", v)
		}
		if len(f.starts) != i+1 || !slices.Equal(f.starts[i], []string{bl, filepath.Join(dir, "house.blend")}) {
			t.Fatal(f.starts)
		}
		pref := filepath.Join(f.env["BLENDER_USER_RESOURCES"], "config", "userpref.blend")
		if b, _ := os.ReadFile(pref); string(b) != "mine" {
			t.Errorf("settings %q", b)
		}
		if f.env["TEMP"] != r.h.exchange("blender") {
			t.Error(f.env)
		}
		os.WriteFile(pref, []byte("changed in the cage"), 0o644) // and gone the next time
		f.set(cage.Free)
	}
	if b, _ := os.ReadFile(filepath.Join(mine, "userpref.blend")); string(b) != "mine" {
		t.Error("the user's own settings changed")
	}
	if l, _ := filepath.Glob(filepath.Join(r.h.cageDir("blender"), "home-*")); len(l) != 1 {
		t.Error("old settings are left:", l)
	}
}
