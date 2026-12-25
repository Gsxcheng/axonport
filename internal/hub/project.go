package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"hub.local/internal/blender"
	"hub.local/internal/cage"
	"hub.local/internal/keep"
	"hub.local/internal/plugin"
)

// Project is a folder in which an AI may do as it likes, because the program
// that works for it is kept in there by Windows.
type Project struct {
	Folder  string  `json:"folder"`
	Cage    cage.ID `json:"cage"`
	Program string  `json:"program,omitempty"` // the user's choice of Blender
	// Sees are folders of the user's own that a program in the cage can look
	// into after all, for instance because they were moved to another drive.
	Sees []string `json:"sees,omitempty"`
}

// Fence is what holds a program in a folder. Tests have one of their own.
type Fence interface {
	New() cage.ID
	Fits(dir string) error
	Own() []string // the user's own folders, such as the desktop
	Open(id cage.ID, dir string) error
	Add(id cage.ID, dir string, names []string) error
	Close(id cage.ID, dir string) error
	Port(id cage.ID, port int) (cage.Port, error)
	Start(id cage.ID, args []string, dir string, env map[string]string) (int, error)
	Run(id cage.ID, args []string, dir string, env map[string]string, most time.Duration) (string, int, error)
}

// projects is what is known about them while this program runs.
type projects struct {
	mu   sync.Mutex
	busy map[string]string      // plugin, and what is being done with its folder
	last map[string]plugin.Text // what went wrong with it
	kept map[string]*keep.Store

	seen   *Project // what peek found last, and when
	at     time.Time
	exe    string
	scenes []string
}

// projectable says whether a plugin's program can be kept in a folder. For now
// that is Blender, in the plugin that comes with this program.
func (h *Hub) projectable(id string) bool {
	return h.opt.Fence != nil && id == "blender" && h.builtin(id) && h.store.Plugin(id).Source == nil
}

func (h *Hub) cageDir(id string) string { return filepath.Join(h.opt.DataDir, "cage", id) }

// exchange is where Blender and the plugin's program hand files to each other.
func (h *Hub) exchange(id string) string { return filepath.Join(h.cageDir(id), "tmp") }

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
		return "", problem("要写完整的文件夹地址，比如 D:\\项目\\房子。", `Write the whole address of the folder, such as D:\projects\house.`)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", problem("找不到这个文件夹。", "There is no such folder.")
	}
	if i, err := os.Stat(real); err != nil || !i.IsDir() {
		return "", problem("这不是一个文件夹。", "This is not a folder.")
	}
	if filepath.Dir(real) == real {
		return "", problem("不能选整个盘。在里面建一个文件夹，专门放这个项目。", "A whole drive is too much. Make a folder in it for this project.")
	}
	home, _ := os.UserHomeDir()
	exe, _ := os.Executable()
	hold := []string{home, h.opt.DataDir, h.opt.PluginsDir, filepath.Dir(exe), os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData"), os.Getenv("OneDrive")}
	for _, d := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Videos", "Music", "AppData"} {
		hold = append(hold, filepath.Join(home, d), filepath.Join(os.Getenv("OneDrive"), d))
	}
	if p := blender.Find(); p != "" {
		hold = append(hold, filepath.Dir(p))
	}
	for _, d := range hold {
		if d != "" && filepath.IsAbs(d) && within(whole(d), real) {
			return "", problem("这个文件夹太大，里面有别的东西。选一个专门放这个项目的文件夹。", "This folder holds other things as well. Choose one that is only for this project.")
		}
	}
	for _, d := range []string{h.opt.DataDir, h.opt.PluginsDir, filepath.Join(home, "AppData"), os.Getenv("SystemRoot"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData")} {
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
	if !h.projectable(id) {
		return problem("这个插件用不了项目文件夹。", "This plugin cannot use a project folder.")
	}
	real := ""
	if strings.TrimSpace(folder) != "" {
		var err error
		if real, err = h.fit(folder); err != nil {
			return err
		}
	}
	old := h.store.Plugin(id).Project
	if old != nil {
		if who, _ := h.opt.Fence.Port(old.Cage, h.port(id)); who == cage.Inside {
			return problem("项目文件夹里的 Blender 还开着。先存好、关掉它。", "The Blender in the project folder is still open. Save and close it first.")
		}
	}
	what := "end"
	if real != "" {
		what = "open"
	}
	return h.work(id, what, func() error {
		if old != nil {
			if err := h.opt.Fence.Close(old.Cage, old.Folder); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err := h.setProject(id, nil); err != nil {
				return err
			}
			os.RemoveAll(h.cageDir(id))
		}
		if real == "" {
			return h.renewPlugin(id)
		}
		p := &Project{Folder: real, Cage: h.opt.Fence.New()}
		if old != nil {
			p.Program = old.Program
		}
		if err := h.ready(id, p); err != nil {
			h.opt.Fence.Close(p.Cage, p.Folder)
			return err
		}
		if err := h.setProject(id, p); err != nil {
			return err
		}
		return h.renewPlugin(id)
	})
}

func (h *Hub) setProject(id string, p *Project) error {
	h.projects.mu.Lock()
	delete(h.projects.kept, id)
	h.projects.mu.Unlock()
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

// work does one thing at a time with a plugin's folder, and keeps what went
// wrong for the page.
func (h *Hub) work(id, what string, f func() error) error {
	s := &h.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[id] != "" {
		return problem("上一步还没做完，等一下。", "The last step is not done yet. Wait a moment.")
	}
	s.busy[id] = what
	delete(s.last, id)
	go func() {
		err := f()
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, id)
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

// ready opens the folder for the cage, keeps a copy of what is in it, and
// checks that the cage holds.
func (h *Hub) ready(id string, p *Project) error {
	if err := h.opt.Fence.Open(p.Cage, p.Folder); err != nil {
		return err
	}
	// Windows' own folders of the user are out of reach in there, so it gets
	// its own. Graphics drivers keep the shaders they have built in them, and
	// without that every start of Blender would build all of them again.
	mine := h.home(id)
	for _, d := range []string{h.exchange(id), filepath.Join(mine, "AppData", "Local"), filepath.Join(mine, "AppData", "Roaming")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	for _, d := range []string{h.exchange(id), h.cache(id)} {
		if err := h.opt.Fence.Open(p.Cage, d); err != nil {
			return err
		}
	}
	k, err := h.keeper(id, p)
	if err != nil {
		return err
	}
	if _, err := k.Look(); err != nil {
		return err
	}
	return h.check(id, p)
}

func (h *Hub) cache(id string) string { return filepath.Join(h.cageDir(id), "cache") }
func (h *Hub) home(id string) string  { return filepath.Join(h.cache(id), "home") }

func (h *Hub) keeper(id string, p *Project) (*keep.Store, error) {
	s := &h.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.kept[id]; k != nil {
		return k, nil
	}
	k, err := keep.Open(h.keptIn(p.Folder), p.Folder, keep.Usual)
	if err == nil {
		s.kept[id] = k
	}
	return k, err
}

// Trial is what a copy of this program does in the cage, to see that it holds.
type Trial struct {
	In    string   `json:"in"`    // a folder that must be open
	Write []string `json:"write"` // folders that must not take a new file
	Read  []string `json:"read"`  // files that must not be readable
	Look  []string `json:"look"`  // folders that it would be good to keep it from looking into
}

// Try is the trial itself. It returns what is not as it must be, and which of
// the folders in Look it can look into.
func (t Trial) Try() (wrong, sees []string) {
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
				sees = append(sees, d)
			}
			f.Close()
		}
	}
	return wrong, sees
}

// TrialFlag starts a trial; the trial itself follows as JSON.
const TrialFlag = "--cage-trial"

func (h *Hub) check(id string, p *Project) error {
	home, _ := os.UserHomeDir()
	t := Trial{In: p.Folder, Write: []string{h.opt.DataDir, h.opt.PluginsDir, home, filepath.Dir(p.Folder)}, Read: []string{filepath.Join(h.opt.DataDir, "config.json")}, Look: h.opt.Fence.Own()}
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
	dir, err := os.MkdirTemp(h.cageDir(id), "trial-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	mine := filepath.Join(dir, "trial.exe")
	if err := os.WriteFile(mine, raw, 0o700); err != nil {
		return err
	}
	if err := h.opt.Fence.Open(p.Cage, dir); err != nil {
		return err
	}
	out, code, err := h.opt.Fence.Run(p.Cage, []string{mine, TrialFlag, string(b)}, dir, map[string]string{"TEMP": h.exchange(id), "TMP": h.exchange(id)}, 30*time.Second)
	var seen struct{ Sees []string }
	if err == nil && code == 0 {
		err = json.Unmarshal([]byte(out), &seen)
	}
	if err != nil || code != 0 {
		h.Log.Print(fmt.Sprintf("%s: the project folder does not hold: %v, %d, %s", id, err, code, strings.TrimSpace(out)))
		return problem("试了一下，Windows 在这台电脑上没能把它关在文件夹里，所以没有启用。原因在日志里。", "A trial showed that Windows does not keep it in the folder on this computer, so it was not switched on. The log has the reason.")
	}
	p.Sees = seen.Sees
	return nil
}

// OpenProject starts Blender in the project folder, with one of the files there
// or without.
func (h *Hub) OpenProject(id, file string) error {
	p := h.store.Plugin(id).Project
	if p == nil || !h.projectable(id) {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	exe := h.program(p)
	if exe == "" {
		return problem("没找到 Blender。先打开一次 Blender，再点这里。", "Blender was not found. Open Blender once, then try again.")
	}
	args := []string{exe}
	if file != "" {
		if !filepath.IsLocal(filepath.FromSlash(file)) || !strings.EqualFold(filepath.Ext(file), ".blend") {
			return problem("只能打开项目文件夹里的 .blend 文件。", "Only .blend files in the project folder can be opened.")
		}
		full := filepath.Join(p.Folder, filepath.FromSlash(file))
		if _, err := os.Stat(full); err != nil {
			return problem("这个文件不在了。", "This file is gone.")
		}
		args = append(args, full)
	}
	switch who, err := h.opt.Fence.Port(p.Cage, h.port(id)); {
	case err != nil:
		return err
	case who == cage.Inside:
		return problem("项目文件夹里的 Blender 已经开着了。", "The Blender in the project folder is open already.")
	case who == cage.Others:
		return problem("先把现在开着的 Blender 存好、关掉，再点这里。两个 Blender 不能同时连。", "Save and close the Blender that is open now, then try again. Two of them cannot be connected at once.")
	}
	return h.work(id, "start", func() error {
		now := *p
		if err := h.ready(id, &now); err != nil {
			return err
		}
		if err := h.store.Update(id, func(c *PluginConfig) { c.Project = &now }); err != nil {
			return err
		}
		// Settings that code in the cage could have changed are never used again.
		old, _ := filepath.Glob(filepath.Join(h.cageDir(id), "home-*"))
		for _, d := range old {
			os.RemoveAll(d)
		}
		home, err := os.MkdirTemp(h.cageDir(id), "home-")
		if err != nil {
			return err
		}
		if from := blender.Settings(exe, os.Getenv("APPDATA")); from != "" {
			if err := blender.Copy(from, home); err != nil {
				return err
			}
		}
		if err := h.opt.Fence.Open(p.Cage, home); err != nil {
			return err
		}
		tmp, cache, mine := h.exchange(id), h.cache(id), h.home(id)
		pid, err := h.opt.Fence.Start(p.Cage, args, p.Folder, map[string]string{"TEMP": tmp, "TMP": tmp, "BLENDER_USER_RESOURCES": home,
			"USERPROFILE": mine, "LOCALAPPDATA": filepath.Join(mine, "AppData", "Local"), "APPDATA": filepath.Join(mine, "AppData", "Roaming"),
			"OPTIX_CACHE_PATH": filepath.Join(cache, "optix"), "CUDA_CACHE_PATH": filepath.Join(cache, "cuda")})
		if err != nil {
			return err
		}
		h.Log.Print(fmt.Sprintf("%s: started in the project folder, process %d", id, pid))
		// It is of no use without the plugin. One that runs already may still
		// hold on to the program that was open before, and fail once.
		if r, err := h.runner(id); err == nil && h.store.Plugin(id).Approved != "" {
			if r.on() {
				h.Stop(id)
			}
			h.Start(id, "")
		}
		return nil
	})
}

func (h *Hub) program(p *Project) string {
	if p.Program != "" && blender.Is(p.Program) {
		return p.Program
	}
	return blender.Find()
}

// free says whether everything that a plugin's program does now is held in the
// project folder, with a copy of what is there. Then only what Windows does
// not hold is worth a question.
func (h *Hub) free(id string) bool {
	p := h.store.Plugin(id).Project
	if p == nil || !h.projectable(id) {
		return false
	}
	port := h.port(id)
	if who, err := h.opt.Fence.Port(p.Cage, port); err != nil || who != cage.Inside {
		return false
	}
	fail := func(err error) bool { h.Log.Print(id + ": project folder: " + err.Error()); return false }
	k, err := h.keeper(id, p)
	if err != nil {
		return fail(err)
	}
	l, err := k.Look()
	if err != nil {
		return fail(err)
	}
	if err := h.opt.Fence.Add(p.Cage, p.Folder, l.Fresh); err != nil { // moved in by the user since
		return fail(err)
	}
	who, err := h.opt.Fence.Port(p.Cage, port) // looking may have taken a while
	return err == nil && who == cage.Inside
}

// Restore puts back what was in the project folder.
func (h *Hub) Restore(id, entry string) error {
	p := h.store.Plugin(id).Project
	if p == nil {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	k, err := h.keeper(id, p)
	if err != nil {
		return err
	}
	if err := k.Restore(entry); err != nil {
		return err
	}
	return h.opt.Fence.Open(p.Cage, p.Folder)
}

// ProjectView is the project folder for the page.
type ProjectView struct {
	Folder  string      `json:"folder,omitempty"`
	Blender string      `json:"blender,omitempty"`
	State   string      `json:"state"`          // none, closed, open, or other: a Blender that was not started from here
	Busy    string      `json:"busy,omitempty"` // open, end or start
	Problem plugin.Text `json:"problem,omitempty"`
	Scenes  []string    `json:"scenes,omitempty"`
	Sees    []string    `json:"sees,omitempty"`
	Kept    *keep.View  `json:"kept,omitempty"`
}

func (h *Hub) projectView(id string) *ProjectView {
	if !h.projectable(id) {
		return nil
	}
	v := &ProjectView{State: "none"}
	h.projects.mu.Lock()
	v.Busy, v.Problem = h.projects.busy[id], h.projects.last[id]
	k := h.projects.kept[id]
	h.projects.mu.Unlock()
	p := h.store.Plugin(id).Project
	if p == nil {
		return v
	}
	v.Folder, v.Sees, v.State = p.Folder, p.Sees, "closed"
	switch who, err := h.opt.Fence.Port(p.Cage, h.port(id)); {
	case err != nil || who == cage.Others:
		v.State = "other"
	case who == cage.Inside:
		v.State = "open"
	}
	if v.Busy == "" {
		if k == nil {
			k, _ = h.keeper(id, p)
		}
		if k != nil {
			kept := k.View(50)
			v.Kept = &kept
		}
	}
	v.Blender, v.Scenes = h.peek(p)
	return v
}

// peek finds what takes a while to find out, and remembers it for some
// seconds, because an open page asks every second.
func (h *Hub) peek(p *Project) (exe string, scenes []string) {
	s := &h.projects
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen != p || time.Since(s.at) > 5*time.Second {
		s.seen, s.at, s.exe, s.scenes = p, time.Now(), h.program(p), blender.Scenes(p.Folder, 30)
	}
	return s.exe, s.scenes
}

// keptIn names the folder with the copies of a project folder. They stay when
// the user stops using it, and are there again when they come back to it.
func (h *Hub) keptIn(folder string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(folder)))
	return filepath.Join(h.opt.DataDir, "kept", hex.EncodeToString(sum[:8]))
}
