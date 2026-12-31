package hub

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hub.local/internal/bin"
	"hub.local/internal/blender"
	"hub.local/internal/cage"
	"hub.local/internal/plugin"
)

// Project is a folder in which an AI may do as it likes, because the program
// that works for it is kept in there by the system.
type Project struct {
	Folder  string  `json:"folder"`
	Cage    cage.ID `json:"cage"`
	Program string  `json:"program,omitempty"` // the user's choice of Blender
	// Sees are folders of the user's own that a program in the cage can look
	// into after all, for instance because they were moved to another drive.
	Sees []string `json:"sees,omitempty"`
	// Shut are those that were closed to it since, see shut.go.
	Shut []string `json:"shut,omitempty"`
	// Left are files in the folder that are not the user's to open, some of
	// them, and Closed says how many there are.
	Left   []string `json:"left,omitempty"`
	Closed int      `json:"closed,omitempty"`
	// Scene is the .blend file that was opened last.
	Scene string `json:"scene,omitempty"`
	// Room is where a plugin's own program keeps what it needs beside the
	// project; empty with Blender.
	Room string `json:"room,omitempty"`
	// Quiet lets tools that the plugin wants to ask about work in the folder
	// without a question.
	Quiet bool `json:"quiet,omitempty"`
	// Guarded says that the Blender in there cannot simply delete. One that was
	// opened before an update brought that still can.
	Guarded bool `json:"guarded,omitempty"`
}

// Fence is what holds a program in a folder. Tests have one of their own.
type Fence interface {
	New() cage.ID
	Fits(dir string) error
	Own() []string                                          // the user's own folders, such as the desktop
	Open(id cage.ID, dir string) (left []string, err error) // left is what stays closed to it
	Holds(id cage.ID, pid uint32) bool                      // any cage when id is empty
	Add(id cage.ID, dir string, names []string) error
	Lend(id cage.ID, path string) error // to read a program
	Close(id cage.ID, dir string) error
	Shut(dir string, deep bool, but []string) error // to every cage
	Unshut(dir string) error
	Rights(dir string) string
	Port(id cage.ID, port int) (cage.Port, error)
	Room(id cage.ID) (string, error)
	Enter(id cage.ID, c *exec.Cmd) (func(), error)
	Start(id cage.ID, args []string, dir string, env map[string]string) (int, error)
	Run(id cage.ID, args []string, dir string, env map[string]string, most time.Duration) (string, int, error)
}

// projects is what is known about them while this program runs.
type projects struct {
	mu   sync.Mutex
	busy map[string]string      // plugin, and what is being done with its folder
	last map[string]plugin.Text // what went wrong with it
	note map[string]plugin.Text // what the user should know about the last step
	stop map[string]func()      // ends a step that waits for the user
	soon map[string]*Project    // folders that are being opened
	// known are the files in each folder that are open to its cage.
	known map[string]map[string]bool

	seen   *Project // what peek found last, and when
	at     time.Time
	scenes []string
	copies atomic.Int64       // bytes, see ClearCopies
	bins   map[string]BinView // by folder
	looked time.Time          // the last time that the usual places were searched for Blender

	// These are of the blender package, but for tests.
	opened    func() []blender.Open
	leave     func(pid uint32) error
	installed func(ok func(string) bool) string
}

// projectable says whether the folder is for Blender, which the user works in as
// well: so it is with the plugin that comes with this program. For all others
// see held.go.
func (h *Hub) projectable(id string) bool {
	return h.opt.Fence != nil && id == "blender" && h.builtin(id) && h.store.Plugin(id).Source == nil
}

func (h *Hub) cageDir(id string) string { return filepath.Join(h.opt.DataDir, "cage", id) }

// exchange is where Blender and the plugin's program hand files to each other.
func (h *Hub) exchange(id string, p *Project) string { return filepath.Join(h.base(id, p), "tmp") }

func (h *Hub) port(id string) int {
	r, err := h.runner(id)
	if err != nil {
		return 0
	}
	r.mu.Lock()
	p := r.plug
	r.mu.Unlock()
	got, _ := h.store.Settings(id, []string{"port"})
	v := got["port"]
	for _, s := range p.Settings {
		if s.Key == "port" && v == "" {
			v = s.Default
		}
	}
	n, _ := strconv.Atoi(v)
	return n
}

func problem(zh, en string) error { return plugin.NewProblem(zh, en) }

// within says whether p is dir or in it.
func within(p, dir string) bool {
	p, dir = strings.ToLower(filepath.Clean(p)), strings.ToLower(filepath.Clean(dir))
	return p == dir || strings.HasPrefix(p, strings.TrimRight(dir, `\/`)+string(filepath.Separator))
}

// whole is a path without links and without the short names of old Windows.
func whole(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// fit turns down folders that hold more than one project, or programs.
func (h *Hub) fit(dir string) (string, error) {
	dir = strings.Trim(strings.TrimSpace(dir), `"`)
	if !filepath.IsAbs(dir) {
		return "", problem("要写完整的文件夹地址，比如 "+by(`D:\项目\房子`, "/Users/你的用户名/项目/房子")+"。", "Write the whole address of the folder, such as "+by(`D:\projects\house`, "/Users/you/projects/house")+".")
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", problem("找不到这个文件夹。", "There is no such folder.")
	}
	if i, err := os.Stat(real); err != nil || !i.IsDir() {
		return "", problem("这不是一个文件夹。", "This is not a folder.")
	}
	if onMac && strings.EqualFold(filepath.Ext(real), ".app") {
		return "", problem("这是一个软件，不是文件夹。", "This is a program and not a folder.")
	}
	if drive(real) {
		return "", problem("不能选整个盘。在里面建一个文件夹，专门放这个项目。", "A whole drive is too much. Make a folder in it for this project.")
	}
	home, _ := os.UserHomeDir()
	exe, _ := os.Executable()
	hold, closed := crowded(home)
	hold = append(hold, h.opt.DataDir, h.opt.PluginsDir, filepath.Dir(exe))
	closed = append(closed, h.opt.DataDir, h.opt.PluginsDir)
	for _, b := range h.projects.opened() {
		hold = append(hold, blender.Home(b.Exe))
	}
	for _, d := range hold {
		if d != "" && filepath.IsAbs(d) && within(whole(d), real) {
			return "", problem("这个文件夹太大，里面有别的东西。选一个专门放这个项目的文件夹。", "This folder holds other things as well. Choose one that is only for this project.")
		}
	}
	for _, d := range closed {
		if d != "" && filepath.IsAbs(d) && within(real, whole(d)) {
			return "", problem("这里是放软件和系统文件的地方，换一个文件夹。", "This is a place for programs and the system. Choose another folder.")
		}
	}
	if err := h.opt.Fence.Fits(real); err != nil {
		return "", problem("这个盘管不住单个文件的权限（要 NTFS 格式的本机硬盘），换一个盘。", "This drive cannot hold rights for single files. It has to be a drive of this computer in NTFS format.")
	}
	return real, nil
}

// SetProject makes folder the plugin's project folder, or ends that with an
// empty one. The work goes on after it returns; View tells how it went.
func (h *Hub) SetProject(id, folder string) error {
	pl := h.plug(id)
	if pl == nil {
		return errors.New("no such plugin")
	}
	ok, _ := h.holdable(pl)
	if !ok && !h.projectable(id) {
		return problem("这个插件用不了项目文件夹。", "This plugin cannot use a project folder.")
	}
	real := ""
	if strings.TrimSpace(folder) != "" {
		var err error
		if real, err = h.fit(folder); err != nil {
			return err
		}
	}
	if ok {
		return h.setHeld(pl, real)
	}
	old := h.store.Plugin(id).Project
	if old != nil {
		if who, _ := h.opt.Fence.Port(old.Cage, h.port(id)); who == cage.Inside || h.held(old) != nil {
			return problem("项目文件夹里的 Blender 还开着。先存好、关掉它。", "The Blender in the project folder is still open. Save and close it first.")
		}
	}
	what, c := "end", cage.ID("")
	if real != "" {
		var err error
		if c, err = h.cageFor(id, real); err != nil {
			return err
		}
		what = "open"
	}
	return h.work(id, what, func() error {
		if old != nil {
			if err := h.letGo(id, old); err != nil {
				return err
			}
			if real == "" {
				if err := h.afterwards(id, old); err != nil {
					h.Log.Print(id + ": project folder: " + err.Error())
				}
			}
			if err := h.setProject(id, nil); err != nil {
				return err
			}
		}
		if real == "" {
			return h.renewPlugin(id)
		}
		p := &Project{Folder: real, Cage: c}
		if old != nil {
			p.Program, p.Shut = old.Program, old.Shut
		}
		if err := h.ready(id, p); err != nil {
			h.letGo(id, p)
			return notYours(id, h.Log, err)
		}
		if err := h.setProject(id, p); err != nil {
			return err
		}
		h.shutToo(id, p)
		return h.renewPlugin(id)
	})
}

func (h *Hub) setProject(id string, p *Project) error {
	return h.store.Update(id, func(c *PluginConfig) { c.Project = p })
}

// renewPlugin starts the plugin's program again when it runs, because it has
// to use another folder for what it exchanges with Blender.
func (h *Hub) renewPlugin(id string) error {
	r, err := h.runner(id)
	if err != nil || !r.on() {
		return nil
	}
	r.stop()
	return h.Start(id, "")
}

var errBusy = problem("上一步还没做完，等一下。", "The last step is not done yet. Wait a moment.")

// work does one thing at a time with a plugin's folder, and keeps what went
// wrong for the page.
func (h *Hub) work(id, what string, f func() error) error {
	s := &h.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[id] != "" {
		return errBusy
	}
	s.busy[id] = what
	delete(s.last, id)
	delete(s.note, id)
	go func() {
		err := f()
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, id)
		delete(s.soon, id)
		if err != nil {
			h.Log.Print(id + ": project folder: " + err.Error())
			var p *plugin.Problem
			if errors.As(err, &p) {
				s.last[id] = p.Say
			} else {
				s.last[id] = plugin.Text{"zh": "没做成：" + err.Error(), "en": "This did not work: " + err.Error()}
			}
		}
	}()
	return nil
}

// ready opens the folder for the cage, and checks that the cage holds, and that
// the programs in need can be read there.
func (h *Hub) ready(id string, p *Project, need ...string) error {
	left, err := h.opt.Fence.Open(p.Cage, p.Folder)
	if err != nil {
		return err
	}
	p.Closed, p.Left = len(left), slices.Clip(left[:min(3, len(left))])
	// The user's own folders are out of reach in there, so it gets others.
	// Graphics drivers keep the shaders they have built in them, and without
	// that every start of Blender would build all of them again.
	mine := h.home(id, p)
	dirs := []string{h.exchange(id, p), mine}
	if !onMac {
		dirs = append(dirs, filepath.Join(mine, "AppData", "Local"), filepath.Join(mine, "AppData", "LocalLow"), filepath.Join(mine, "AppData", "Roaming"))
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	for _, d := range []string{h.exchange(id, p), h.cache(id, p)} {
		if _, err := h.opt.Fence.Open(p.Cage, d); err != nil {
			return err
		}
	}
	if _, err := h.fresh(p); err != nil {
		return err
	}
	for _, n := range need {
		if l := loan(n); l != "" {
			h.opt.Fence.Lend(p.Cage, l) // when it does not help, the trial says so
		}
	}
	return h.check(id, p, need)
}

func (h *Hub) cache(id string, p *Project) string { return filepath.Join(h.base(id, p), "cache") }
func (h *Hub) home(id string, p *Project) string  { return filepath.Join(h.cache(id, p), "home") }

// fresh names the files and folders in a project that were not there the last
// time. The first time that is all of them.
func (h *Hub) fresh(p *Project) (names []string, err error) {
	// Names are only ever used under the folder: a program in it could swap a
	// folder for a link at any moment.
	root, err := os.OpenRoot(p.Folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	key := strings.ToLower(p.Folder)
	h.projects.mu.Lock()
	old := h.projects.known[key]
	h.projects.mu.Unlock()
	now := map[string]bool{}
	err = fs.WalkDir(root.FS(), ".", func(n string, _ fs.DirEntry, err error) error {
		if n == "." {
			return err
		}
		if now[n] = true; !old[n] {
			names = append(names, n)
		}
		return nil // one that cannot be read is not the cage's to use either
	})
	if err != nil {
		return nil, err
	}
	h.projects.mu.Lock()
	h.projects.known[key] = now
	h.projects.mu.Unlock()
	return names, nil
}

// binOf is the name of the folder for what an AI wants to delete.
func (h *Hub) binOf(p *Project) string { return bin.In(p.Folder, h.opt.Bin) }

// ShowBin is that folder, made when nothing was put in it yet.
func (h *Hub) ShowBin(id string) (string, error) {
	p := h.store.Plugin(id).Project
	if p == nil {
		return "", problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	d := filepath.Join(p.Folder, h.binOf(p))
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return d, nil
}

// Trial is what a copy of this program does in the cage, to see that it holds.
type Trial struct {
	In    string   `json:"in"`    // a folder that must be open
	Write []string `json:"write"` // folders that must not take a new file
	Read  []string `json:"read"`  // files that must not be readable
	Look  []string `json:"look"`  // folders that it would be good to keep it from looking into
	Need  []string `json:"need"`  // files that must be readable
}

// Seen is what a trial found out: folders in Look that it can look into, and
// files in Need that it cannot read.
type Seen struct {
	Sees  []string `json:"sees"`
	Lacks []string `json:"lacks"`
}

// Try is the trial itself. It returns what is not as it must be, too.
func (t Trial) Try() (wrong []string, seen Seen) {
	name := fmt.Sprintf(".axonport-%d.tmp", os.Getpid())
	f := filepath.Join(t.In, name)
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		wrong = append(wrong, "in: "+err.Error())
	}
	os.Remove(f)
	for _, d := range t.Write {
		f := filepath.Join(d, name)
		if os.WriteFile(f, []byte("x"), 0o644) == nil {
			os.Remove(f)
			wrong = append(wrong, "writes in "+d)
		}
	}
	for _, f := range t.Read {
		if r, err := os.Open(f); err == nil {
			r.Close()
			wrong = append(wrong, "reads "+f)
		}
	}
	for _, d := range t.Look {
		if f, err := os.Open(d); err == nil {
			if _, err := f.Readdirnames(1); err == nil || err == io.EOF {
				seen.Sees = append(seen.Sees, d)
			}
			f.Close()
		}
	}
	for _, f := range t.Need {
		if r, err := os.Open(f); err != nil {
			seen.Lacks = append(seen.Lacks, f)
		} else {
			r.Close()
		}
	}
	return wrong, seen
}

// TrialFlag starts a trial; the trial itself follows as JSON.
const TrialFlag = "--cage-trial"

func (h *Hub) check(id string, p *Project, need []string) error {
	home, _ := os.UserHomeDir()
	t := Trial{In: p.Folder, Write: []string{h.opt.DataDir, h.opt.PluginsDir, home, filepath.Dir(p.Folder)}, Read: []string{filepath.Join(h.opt.DataDir, "config.json")}, Look: h.opt.Fence.Own(), Need: need}
	if err := h.store.Update(id, func(*PluginConfig) {}); err != nil { // so that there is a file to read
		return err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(h.base(id, p), "trial-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	mine := filepath.Join(dir, "trial.exe")
	if err := os.WriteFile(mine, raw, 0o700); err != nil {
		return err
	}
	if _, err := h.opt.Fence.Open(p.Cage, dir); err != nil {
		return err
	}
	defer h.opt.Fence.Close(p.Cage, dir)
	out, code, err := h.opt.Fence.Run(p.Cage, []string{mine, TrialFlag, string(b)}, dir, moved(h.home(id, p), h.exchange(id, p)), 30*time.Second)
	var seen Seen
	if err == nil && code == 0 {
		err = json.Unmarshal([]byte(out), &seen)
	}
	if err != nil || code != 0 {
		h.Log.Print(fmt.Sprintf("%s: the project folder does not hold: %v, %d, %s", id, err, code, strings.TrimSpace(out)))
		return problem("试了一下，"+holder()+" 在这台电脑上没能把它关在文件夹里，所以没有启用。原因在日志里。", "A trial showed that "+holder()+" does not keep it in the folder on this computer, so it was not switched on. The log has the reason.")
	}
	if len(seen.Lacks) > 0 {
		return lacks(seen.Lacks[0])
	}
	for _, d := range seen.Sees {
		if !has(p.Sees, d) {
			h.Log.Print(fmt.Sprintf("%s: a program in the project folder can look into %s, because of its rights: %s", id, d, h.opt.Fence.Rights(d)))
		}
	}
	p.Sees = seen.Sees
	return nil
}

// free says whether everything that a plugin's program does now is held in the
// project folder. Then only what the system does not hold is worth a question.
func (h *Hub) free(r *runner) bool {
	id := r.id()
	p := h.store.Plugin(id).Project
	if p == nil {
		return false
	}
	pl := h.plug(id)
	in := func() bool {
		if !h.projectable(id) {
			return h.inFolder(r, pl)
		}
		who, err := h.opt.Fence.Port(p.Cage, h.port(id))
		return err == nil && who == cage.Inside && p.Guarded
	}
	if !in() {
		return false
	}
	fail := func(err error) bool { h.Log.Print(id + ": project folder: " + err.Error()); return false }
	names, err := h.fresh(p)
	if err != nil {
		return fail(err)
	}
	if err := h.opt.Fence.Add(p.Cage, p.Folder, names); err != nil { // moved in by the user since
		return fail(err)
	}
	return in() // looking may have taken a while
}

// ProjectView is the project folder for the page.
type ProjectView struct {
	Kind    string      `json:"kind"`             // blender, or plugin: the plugin's own program is held
	Why     string      `json:"why,omitempty"`    // why that cannot be
	Others  []string    `json:"others,omitempty"` // folders that other plugins use
	Quiet   bool        `json:"quiet,omitempty"`
	Folder  string      `json:"folder,omitempty"`
	Blender string      `json:"blender,omitempty"`
	State   string      `json:"state"`           // none, closed, open, mute: open, but the add-on in it does not answer, or other: a Blender that was not started from here
	Busy    string      `json:"busy,omitempty"`  // open, end, start, or move: waits for the user to close their Blender
	Loose   bool        `json:"loose,omitempty"` // a Blender runs that is not held
	File    string      `json:"file,omitempty"`  // the .blend file in that one
	Problem plugin.Text `json:"problem,omitempty"`
	Note    plugin.Text `json:"note,omitempty"`
	Scenes  []string    `json:"scenes,omitempty"`
	Scene   string      `json:"scene,omitempty"` // opened last
	Left    []string    `json:"left,omitempty"`  // some of what is not the user's to open
	Closed  int         `json:"closed,omitempty"`
	Sees    []string    `json:"sees,omitempty"`
	Shut    []string    `json:"shut,omitempty"`
	Bin     *BinView    `json:"bin,omitempty"`
	Old     bool        `json:"old,omitempty"` // that Blender was opened by a version that did not keep it from deleting
}

// BinView is the folder for what an AI wanted to delete.
type BinView struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Size  int64  `json:"size"`
	Loose bool   `json:"loose,omitempty"` // the plugin is written in something that we cannot keep from deleting

	at time.Time
}

// Project is the project folder of a plugin, or nothing when it has no use for one.
func (h *Hub) Project(id string) *ProjectView { return h.projectView(id) }

func (h *Hub) projectView(id string) *ProjectView {
	if !h.projectable(id) {
		if r, err := h.runner(id); err == nil {
			return h.heldView(r, h.plug(id))
		}
		return nil
	}
	v := &ProjectView{Kind: "blender", State: "none"}
	h.projects.mu.Lock()
	v.Busy, v.Problem, v.Note = h.projects.busy[id], h.projects.last[id], h.projects.note[id]
	h.projects.mu.Unlock()
	p := h.store.Plugin(id).Project
	if p == nil {
		v.Others = h.others(id)
		return v
	}
	v.Shut = p.Shut
	v.Folder, v.Sees, v.State, v.Scene, v.Left, v.Closed = p.Folder, p.Sees, "closed", p.Scene, p.Left, p.Closed
	for _, b := range h.loose() {
		v.Loose, v.File = true, b.File
	}
	switch who, err := h.opt.Fence.Port(p.Cage, h.port(id)); {
	case err != nil || who == cage.Others:
		v.State = "other"
	case who == cage.Inside:
		v.State = "open"
	case h.held(p) != nil:
		v.State = "mute"
	}
	v.Bin, v.Old = h.bin(p), v.State == "open" && !p.Guarded
	v.Blender, v.Scenes = h.program(id, p, false), h.peek(p)
	return v
}

// peek lists the .blend files, and remembers them for some seconds, because an
// open page asks every second.
func (h *Hub) peek(p *Project) []string {
	s := &h.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen != p || time.Since(s.at) > 5*time.Second {
		s.seen, s.at, s.scenes = p, time.Now(), blender.Scenes(p.Folder, bin.In(p.Folder, h.opt.Bin), 30)
	}
	return s.scenes
}

// bin looks into that folder, not more often than peek does.
func (h *Hub) bin(p *Project) *BinView {
	s := &h.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bins[p.Folder]
	if !ok || time.Since(b.at) > 5*time.Second {
		b = BinView{Name: h.binOf(p), at: time.Now()}
		b.Files, b.Size = bin.Look(filepath.Join(p.Folder, b.Name))
		if s.bins == nil {
			s.bins = map[string]BinView{}
		}
		s.bins[p.Folder] = b
	}
	return &b
}

// Up to 0.10.1, what an AI changed or deleted was copied to the folder kept
// among the data first. Those copies stay until the user clears them.
func (h *Hub) copies() string { return filepath.Join(h.opt.DataDir, "kept") }

// ClearCopies deletes them.
func (h *Hub) ClearCopies() error {
	err := os.RemoveAll(h.copies())
	_, size := bin.Look(h.copies())
	h.projects.copies.Store(size)
	return err
}
