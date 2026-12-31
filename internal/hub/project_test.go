package hub

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"hub.local/internal/blender"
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
	left   []string
	runs   []blender.Open // all Blenders
	caged  map[uint32]bool
	mute   bool // the add-on in Blender does not connect
	next   uint32
	room   string
	enters []*exec.Cmd // plugins that were started in a cage
	lacks  string
	shut   map[string]bool
}

const theirs = `D:\Documents`

func (f *fence) opened() []blender.Open {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.runs)
}

// user opens a Blender the usual way.
func (f *fence) user(exe, file string, connected bool) uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	f.runs = append(f.runs, blender.Open{PID: f.next, Exe: exe, File: file})
	if connected {
		f.who = cage.Others
	}
	return f.next
}

func (f *fence) end() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs, f.who = nil, cage.Free
}

func (f *fence) Holds(_ cage.ID, pid uint32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.caged[pid]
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
func (f *fence) Open(_ cage.ID, d string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Contains(d, "theirs") {
		return nil, fmt.Errorf("%s: %w", d, fs.ErrPermission)
	}
	f.open[d] = true
	return f.left, nil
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
func (f *fence) Lend(cage.ID, string) error { return nil }
func (f *fence) Rights(string) string       { return "D:(A;;FR;;;BU)" }
func (f *fence) Shut(d string, _ bool, but []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.shut == nil {
		f.shut = map[string]bool{}
	}
	f.shut[d] = true
	return nil
}
func (f *fence) Unshut(d string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.shut, d)
	return nil
}
func (f *fence) closed() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.shut[theirs] }
func (f *fence) Port(cage.ID, int) (cage.Port, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.who, nil
}
func (f *fence) Room(id cage.ID) (string, error) {
	d := filepath.Join(f.room, string(id))
	return d, os.MkdirAll(d, 0o755)
}
func (f *fence) Enter(id cage.ID, c *exec.Cmd) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enters = append(f.enters, c)
	return func() {}, nil
}
func (f *fence) Start(_ cage.ID, args []string, _ string, env map[string]string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts, f.env = append(f.starts, args), env
	if !f.mute {
		f.who = cage.Inside
	}
	f.next++
	file := ""
	if len(args) > 1 {
		file = args[1]
	}
	f.runs, f.caged[f.next] = append(f.runs, blender.Open{PID: f.next, Exe: args[0], File: file}), true
	return int(f.next), nil
}
func (f *fence) Run(cage.ID, []string, string, map[string]string, time.Duration) (string, int, error) {
	if f.leaks {
		return "writes in C:\\\n", 1, nil
	}
	if f.lacks != "" {
		return `{"lacks":["` + f.lacks + `"]}`, 0, nil
	}
	if f.closed() {
		return `{}`, 0, nil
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
	f := &fence{open: map[string]bool{}, caged: map[uint32]bool{}, room: t.TempDir()}
	r.h.opt.Fence, r.h.opt.Builtin = f, fstest.MapFS{"blender/" + plugin.ManifestName: &fstest.MapFile{Data: []byte("{}")}}
	r.h.projects.opened = f.opened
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
	if v.State != "closed" || v.Folder != dir || !slices.Equal(v.Scenes, []string{"house.blend"}) || v.Bin == nil || v.Bin.Files != 0 || v.Bin.Name != "To delete" || len(v.Sees) != 1 || !f.open[dir] || v.Problem != nil {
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
	f.set(cage.Others)
	deny(remove, "tip")
	// Nor is one held enough that an older version opened: it can delete.
	f.set(cage.Inside)
	deny(remove, "tip")
	if v := r.view("blender").Project; !v.Old || v.State != "open" {
		t.Errorf("%+v", v)
	}
	r.h.store.Update("blender", func(c *PluginConfig) { p := *c.Project; p.Guarded = true; c.Project = &p })
	// In the folder nothing is asked but what Windows does not hold.
	ok(remove)
	ok(hidden)
	ok("import subprocess\nsubprocess.run(['x'])")
	deny("import urllib.request\nurllib.request.urlopen('https://example.com/x')", "")
	deny("import os\nos.remove('x')\nimport urllib.request\nurllib.request.urlopen('https://example.com/x')", "")
	// The level that the user chose still counts.
	r.h.SetAccess("blender", "danger_delete", plugin.Ask)
	deny("x = 1", "")
	r.h.SetAccess("blender", "danger_delete", "")

	// What the user puts there later is open to Blender as well.
	os.WriteFile(filepath.Join(dir, "moved in.png"), nil, 0o644)
	ok(remove)
	if !slices.Contains(f.added, "moved in.png") || slices.Contains(f.added, "house.blend") {
		t.Error("a file that was moved in is not open to Blender:", f.added)
	}
	if d, err := r.h.ShowBin("blender"); err != nil || d != filepath.Join(dir, "To delete") || !within(d, dir) {
		t.Error(d, err)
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

func TestLend(t *testing.T) {
	for exe, want := range map[string]string{
		"/Users/a/.nvm/versions/node/v24.1.0/bin/node":                                         "/Users/a/.nvm/versions/node/v24.1.0",
		"/Users/a/.nvm/versions/node/v24.1.0/lib/node_modules/npm/bin/npx-cli.js":              "/Users/a/.nvm/versions/node/v24.1.0",
		"/Users/a/Library/Application Support/fnm/node-versions/v24.1.0/installation/bin/node": "/Users/a/Library/Application Support/fnm/node-versions/v24.1.0",
		"/Users/a/Applications/Blender.app/Contents/MacOS/Blender":                             "/Users/a/Applications/Blender.app",
		"/Users/a/.bun/bin/bun":    "/Users/a/.bun/bin/bun",
		"/Users/a/work/2024/bin/x": "/Users/a/work/2024/bin/x",
		"/Users/a/work/v1.2/x":     "/Users/a/work/v1.2/x",
	} {
		if got := lend(exe); got != want {
			t.Errorf("%s: %s", exe, got)
		}
	}
}

func TestProjectFolders(t *testing.T) {
	r, _, dir := projectRig(t)
	home, _ := os.UserHomeDir()
	stick := filepath.Join(dir, "stick")
	for _, d := range []string{stick, filepath.Join(home, "Desktop", "house"), filepath.Join(home, by("AppData", "Library"), "x")} {
		os.MkdirAll(d, 0o755)
	}
	exe, _ := os.Executable()
	for _, d := range []string{"house", filepath.Join(dir, "missing"), filepath.Join(dir, "house.blend"), filepath.VolumeName(dir) + string(filepath.Separator), home, filepath.Dir(home),
		filepath.Join(home, "Desktop"), filepath.Join(home, by("AppData", "Library"), "x"), r.h.opt.DataDir, filepath.Join(r.h.opt.DataDir, "logs"), r.dir, r.h.opt.PluginsDir, filepath.Dir(exe), stick} {
		var p *plugin.Problem
		if err := r.h.SetProject("blender", d); !errors.As(err, &p) {
			t.Errorf("%s: %v", d, err)
		}
	}
	if _, err := r.h.fit(filepath.Join(home, "Desktop", "house")); err != nil {
		t.Error(err)
	}
}

func TestOpenProject(t *testing.T) {
	r, f, dir := projectRig(t)
	bl := portable(t, t.TempDir())
	mine := filepath.Join(appData(), by("Blender Foundation/Blender", "Blender"), "5.2", "config")
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "userpref.blend"), []byte("mine"), 0o644)
	if r.h.OpenProject("blender", "") == nil {
		t.Error("opened without a folder")
	}
	r.h.SetProject("blender", dir)
	r.idle()
	if err := r.h.OpenProject("blender", ""); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Error("opened without a Blender:", err)
	}
	if err := r.h.SetProgram("blender", dir); err == nil {
		t.Error("a folder without Blender was taken")
	}
	if err := r.h.SetProgram("blender", blender.Home(bl)); err != nil {
		t.Fatal(err)
	}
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
		if filepath.Clean(f.env[by("TEMP", "TMPDIR")]) != r.h.exchange("blender", r.h.store.Plugin("blender").Project) {
			t.Error(f.env)
		}
		os.WriteFile(pref, []byte("changed in the cage"), 0o644) // and gone the next time
		f.end()
	}
	if b, _ := os.ReadFile(filepath.Join(mine, "userpref.blend")); string(b) != "mine" {
		t.Error("the user's own settings changed")
	}
	if l, _ := filepath.Glob(filepath.Join(r.h.cageDir("blender"), "home-*")); len(l) != 1 {
		t.Error("old settings are left:", l)
	}
}

// portable makes a Blender as it comes out of the .zip, or on a Mac the app.
func portable(t *testing.T, dir string) string {
	exe := filepath.Join(dir, filepath.FromSlash(by("blender-5.2.6-windows-x64/blender.exe", "Blender.app/Contents/MacOS/Blender")))
	with := filepath.Join(filepath.Dir(exe), filepath.FromSlash(by("5.2", "../Resources/5.2")))
	if err := errors.Join(os.MkdirAll(filepath.Dir(exe), 0o755), os.MkdirAll(with, 0o755)); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(exe, nil, 0o755)
	return exe
}

// A portable Blender is registered nowhere. It is remembered from the moment
// that it is seen, also when it is one that the user is connected with.
func TestBlenderIsRemembered(t *testing.T) {
	r, f, dir := projectRig(t)
	exe := portable(t, t.TempDir())
	r.h.SetProject("blender", dir)
	r.idle()
	if v := r.view("blender").Project; v.Blender != "" || v.Loose {
		t.Errorf("%+v", v)
	}
	f.user(exe, `D:\x\house.blend`, true)
	v := r.view("blender").Project
	if v.Blender != exe || !v.Loose || v.File != `D:\x\house.blend` || v.State != "other" {
		t.Errorf("%+v", v)
	}
	f.end()
	if v := r.view("blender").Project; v.Blender != exe || v.Loose || v.State != "closed" {
		t.Errorf("%+v", v)
	}
	if err := r.h.OpenProject("blender", ""); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); v.State != "open" || v.Problem != nil || f.starts[0][0] != exe {
		t.Errorf("%+v %v", v, f.starts)
	}
	// It stays with another folder, and nothing goes while it is open.
	if r.h.SetProject("blender", "") == nil {
		t.Error("the folder was let go under an open Blender")
	}
	f.end()
	other := t.TempDir()
	if err := r.h.SetProject("blender", other); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); v.Blender != exe {
		t.Errorf("%+v", v)
	}
	// One that a program in the cage could have put there is never used.
	os.RemoveAll(filepath.Dir(exe))
	bad := portable(t, r.h.store.Plugin("blender").Project.Folder)
	f.user(bad, "", false)
	if v := r.view("blender").Project; v.Blender != "" || r.h.SetProgram("blender", bad) == nil {
		t.Errorf("%+v", v)
	}
	// The usual places are searched when it is wanted.
	f.end()
	exe = portable(t, t.TempDir())
	r.h.projects.installed = func(ok func(string) bool) string {
		if ok(bad) {
			t.Error("the bad one is fine")
		}
		return exe
	}
	if err := r.h.OpenProject("blender", ""); err != nil {
		t.Fatal(err)
	}
	if v := r.idle(); v.Blender != exe {
		t.Errorf("%+v", v)
	}
}

// When an AI needs Blender and none is open, it opens in the folder by itself.
func TestWake(t *testing.T) {
	r, f, dir := projectRig(t)
	tok := r.token("blender")
	exe := portable(t, t.TempDir())
	r.h.SetProject("blender", dir)
	r.idle()
	r.wait("blender", Running)
	run := func() string {
		_, b := r.post("/blender/mcp", tok, call(2, "danger_delete", "import os\nos.remove('x')"))
		return b
	}
	if b := run(); !strings.Contains(b, "not found") || len(f.starts) != 0 {
		t.Error(b)
	}
	if c := r.h.Calls(); c[0].Decision != "asleep" || c[1].Decision != "wake" || c[1].Status != "error" {
		t.Errorf("%+v", c[:2])
	}
	r.h.SetProgram("blender", exe)
	// Nobody without a token wakes it, and nothing that is switched off.
	r.post("/blender/mcp", "wrong", call(2, "danger_delete", "x = 1"))
	r.h.SetAccess("blender", "danger_delete", plugin.Off)
	run()
	r.h.SetAccess("blender", "danger_delete", "")
	if len(f.starts) != 0 {
		t.Fatal("woken by a call that may not run")
	}
	// Several calls at once open one.
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			if b := run(); strings.Contains(b, "isError") || strings.Contains(b, "not made") {
				t.Error(b)
			}
		})
	}
	all.Wait()
	if len(f.starts) != 1 {
		t.Fatal(f.starts)
	}
	n := 0
	for _, c := range r.h.Calls() {
		if c.Decision == "wake" && c.Status == "ok" && c.Tool == by("blender.exe", "Blender") {
			n++
		}
	}
	if d := r.h.Calls()[0].Decision; n != 1 || d != "folder" {
		t.Error(n, d)
	}
	// The next time it has the file that the user opened last.
	f.end()
	r.h.OpenProject("blender", "house.blend")
	r.idle()
	f.end()
	run()
	if s := f.starts[len(f.starts)-1]; len(s) != 2 || s[1] != filepath.Join(dir, "house.blend") {
		t.Error(s)
	}
	// Calls that come while the plugin starts anew wait for it.
	f.end()
	r.h.OpenProject("blender", "")
	for range 40 {
		if b := run(); strings.Contains(b, "is not running") {
			t.Error(b)
		}
		if r.view("blender").Project.Busy == "" {
			break
		}
	}
	r.idle()
	// Not beside one that is open, whoever it belongs to.
	f.set(cage.Free)
	had := len(f.starts)
	if b := run(); !strings.Contains(b, "not connected") {
		t.Error(b)
	}
	if v := r.view("blender").Project; v.State != "mute" {
		t.Errorf("%+v", v)
	}
	f.end()
	f.user(exe, "", false)
	if b := run(); !strings.Contains(b, "moves it into the project folder") || len(f.starts) != had {
		t.Error(b)
	}
	// Not when the user has switched the plugin off.
	f.end()
	r.h.Stop("blender")
	run()
	if len(f.starts) != had {
		t.Error("woken although the plugin is off")
	}
}

func TestMoveIn(t *testing.T) {
	r, f, dir := projectRig(t)
	exe := portable(t, t.TempDir())
	away := t.TempDir()
	outside := filepath.Join(away, "roof.blend")
	os.WriteFile(outside, []byte("the user's"), 0o644)
	r.h.SetProject("blender", dir)
	r.idle()
	if r.h.MoveIn("blender") == nil {
		t.Error("moved nothing")
	}
	left := make(chan uint32, 9)
	r.h.projects.leave = func(pid uint32) error { left <- pid; return nil }

	// The user says no in Blender.
	pid := f.user(exe, outside, true)
	if err := r.h.MoveIn("blender"); err != nil {
		t.Fatal(err)
	}
	if got := <-left; got != pid {
		t.Error(got, pid)
	}
	if v := r.view("blender").Project; v.Busy != "move" {
		t.Errorf("%+v", v)
	}
	r.h.StopMove("blender")
	if v := r.idle(); v.Problem == nil || v.State != "other" || len(f.starts) != 0 {
		t.Errorf("%+v", v)
	}

	// The file of the user's Blender lies elsewhere: a copy is made, and only one.
	for i, want := range []string{"roof.blend", "roof.blend", "roof (2).blend"} {
		if i == 2 {
			os.WriteFile(outside, []byte("and more"), 0o644)
		}
		if err := r.h.MoveIn("blender"); err != nil {
			t.Fatal(err)
		}
		<-left
		f.end()
		v := r.idle()
		s := f.starts[len(f.starts)-1]
		if v.State != "open" || v.Problem != nil || v.Note == nil || s[1] != filepath.Join(dir, want) {
			t.Fatalf("%+v %v", v, s)
		}
		a, _ := os.ReadFile(outside)
		b, _ := os.ReadFile(s[1])
		if string(a) != string(b) {
			t.Errorf("%q %q", a, b)
		}
		f.end()
		f.user(exe, outside, i == 1)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "roof.blend")); string(b) != "the user's" {
		t.Error("the first copy was overwritten")
	}

	// One that lies in the folder opens as it is.
	f.end()
	f.user(exe, filepath.Join(dir, "house.blend"), true)
	r.h.MoveIn("blender")
	<-left
	f.end()
	if v := r.idle(); v.Note != nil || v.Scene != "house.blend" || v.State != "open" {
		t.Errorf("%+v", v)
	}

	// Two of them, and one that cannot be asked.
	f.end()
	f.user(exe, "", false)
	f.user(exe, "", false)
	if r.h.MoveIn("blender") == nil {
		t.Error("moved one of two")
	}
	f.end()
	f.user(exe, "", true)
	r.h.projects.leave = func(uint32) error { return fs.ErrPermission }
	r.h.MoveIn("blender")
	if v := r.idle(); v.Problem == nil || v.State != "other" {
		t.Errorf("%+v", v)
	}
}

func TestFolderOfSomeoneElse(t *testing.T) {
	r, f, dir := projectRig(t)
	theirs := filepath.Join(dir, "theirs")
	os.Mkdir(theirs, 0o755)
	r.h.SetProject("blender", theirs)
	if v := r.idle(); v.State != "none" || !strings.Contains(v.Problem["en"], "not yours") {
		t.Errorf("%+v", v)
	}
	f.left = []string{"a", "b", "c", "d"}
	r.h.SetProject("blender", dir)
	if v := r.idle(); v.State != "closed" || v.Closed != 4 || len(v.Left) != 3 {
		t.Errorf("%+v", v)
	}
}

func TestLaunch(t *testing.T) {
	r, f, dir := projectRig(t)
	ctx := context.Background()
	if r.h.Launch(ctx, "blender") == nil {
		t.Error("launched without a folder")
	}
	r.h.SetProject("blender", dir)
	r.idle()
	if r.h.Launch(ctx, "blender") == nil {
		t.Error("launched without a Blender")
	}
	r.h.SetProgram("blender", portable(t, t.TempDir()))
	for range 2 { // the second time it only comes to the front
		if err := r.h.Launch(ctx, "blender"); err != nil {
			t.Error(err)
		}
	}
	if len(f.starts) != 1 {
		t.Error(f.starts)
	}
}

// Copies that versions up to 0.10.1 made stay until the user clears them.
func TestOldCopies(t *testing.T) {
	r, _, _ := projectRig(t)
	d := filepath.Join(r.h.opt.DataDir, "kept", "0011")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "x"), []byte("1234"), 0o644)
	h, err := New(r.h.opt)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	for end := time.Now().Add(5 * time.Second); h.View().Copies != 4; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(h.View().Copies)
		}
	}
	if err := h.ClearCopies(); err != nil || h.View().Copies != 0 {
		t.Error(err, h.View().Copies)
	}
	if _, err := os.Stat(d); err == nil {
		t.Error("they are still there")
	}
}
