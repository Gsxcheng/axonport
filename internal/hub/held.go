package hub

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"hub.local/internal/bin"
	"hub.local/internal/cage"
	"hub.local/internal/market"
	"hub.local/internal/pipes"
	"hub.local/internal/plugin"
	"hub.local/internal/proc"
)

// This is the project folder of every plugin but Blender's. There the limit is
// for the plugin's own program, which this program starts, so there is nothing
// for the user to open: choosing the folder is all.

// Why a plugin's program cannot be kept in a folder.
const (
	whyConnects = "connects" // we only connect to a program that others start
	whyAway     = "away"     // it runs in a folder of its own, with what it needs
)

// folderSetting is the key of the setting that names the folder a plugin works
// in. While the plugin is held, that is the project folder.
const folderSetting = "folder"

// holdable says whether a plugin's own program can be kept in a folder, and
// else why not. Without a reason either there is nothing to tell.
func (h *Hub) holdable(p *plugin.Plugin) (bool, string) {
	switch {
	case h.opt.Fence == nil || h.projectable(p.ID) || !p.Supported(h.opt.Headless):
		return false, ""
	case p.Run == nil:
		return false, whyConnects
	}
	if d := strings.TrimLeft(strings.TrimPrefix(p.Run.Cwd, "${dir}"), `/\`); d != "" &&
		(strings.Contains(d, "${") || filepath.IsAbs(plugin.ExpandPath(p.Run.Cwd)) || !filepath.IsLocal(d)) {
		return false, whyAway
	}
	return true, ""
}

func (h *Hub) plug(id string) *plugin.Plugin {
	r, err := h.runner(id)
	if err != nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.plug
}

// heldIn is the project of a plugin whose own program is to be kept in it.
func (h *Hub) heldIn(p *plugin.Plugin) *Project {
	if pr := h.store.Plugin(p.ID).Project; pr != nil {
		if ok, _ := h.holdable(p); ok {
			return pr
		}
	}
	return nil
}

func declares(p *plugin.Plugin, key string) bool {
	return slices.ContainsFunc(p.Settings, func(s plugin.Setting) bool { return s.Key == key })
}

// quietly says whether nothing in the folder has to be asked about with this
// plugin from the start: one that we have tried, and that works on files only.
func (h *Hub) quietly(id string) bool {
	s := h.store.Plugin(id).Source
	return slices.Contains(h.opt.OnFiles, id) && s != nil && s.Kind == "git" &&
		strings.HasPrefix(strings.ToLower(s.URL), "https://github.com/"+strings.ToLower(market.Ours)+"/")
}

// base is the folder for all that a plugin's program needs beside the project.
// The cage can write there.
func (h *Hub) base(id string, p *Project) string {
	if p.Room != "" {
		return filepath.Join(p.Room, id)
	}
	return h.cageDir(id)
}

// sharing says whether another plugin works in the same project folder. They
// have one cage then, because the system keeps one set of rights for a file.
func (h *Hub) sharing(id string, c cage.ID) bool {
	for other, p := range h.projectsNow() {
		if other != id && p.Cage == c {
			return true
		}
	}
	return false
}

func (h *Hub) projectsNow() map[string]*Project {
	h.mu.Lock()
	ids := slices.Collect(maps.Keys(h.runners))
	h.mu.Unlock()
	out := map[string]*Project{}
	for _, id := range ids {
		if p := h.store.Plugin(id).Project; p != nil {
			out[id] = p
		}
	}
	return out
}

// cageFor gives the cage of a folder: the one that is there, or a new one.
func (h *Hub) cageFor(id, folder string) (cage.ID, error) {
	all := h.projectsNow()
	h.projects.mu.Lock()
	defer h.projects.mu.Unlock()
	for other, p := range h.projects.soon { // chosen a moment ago
		all[other] = p
	}
	for other, p := range all {
		if other == id {
			continue
		}
		switch a, b := within(p.Folder, folder), within(folder, p.Folder); {
		case a && b:
			return p.Cage, nil
		case a || b:
			return "", problem("这个文件夹和另一个插件的项目文件夹（"+p.Folder+"）一个套着一个。选同一个，或者选两个分开的。",
				"This folder and the project folder of another plugin ("+p.Folder+") lie one in the other. Choose the same one, or two that are apart.")
		}
	}
	c := h.opt.Fence.New()
	h.projects.soon[id] = &Project{Folder: folder, Cage: c}
	return c, nil
}

// letGo takes a cage's rights back and removes what it had beside the project.
func (h *Hub) letGo(id string, p *Project) error {
	shared := h.sharing(id, p.Cage)
	if !shared {
		if err := h.opt.Fence.Close(p.Cage, p.Folder); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if p.Room != "" {
		if err := h.opt.Fence.Close(p.Cage, h.dataOf(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	os.RemoveAll(h.base(id, p))
	if p.Room != "" {
		os.Remove(p.Room) // the last one, when it is empty
	}
	return nil
}

func (h *Hub) dataOf(id string) string { return filepath.Join(h.opt.DataDir, "data", id) }

// setHeld is SetProject for these plugins. The old folder stays until the new
// one is known to hold, so that the program is never let out by a mistake.
func (h *Hub) setHeld(pl *plugin.Plugin, real string) error {
	id := pl.ID
	old := h.store.Plugin(id).Project
	var c cage.ID
	if real != "" {
		var err error
		if c, err = h.cageFor(id, real); err != nil {
			return err
		}
	}
	what := "end"
	if real != "" {
		what = "open"
	}
	return h.work(id, what, func() error {
		r, err := h.runner(id)
		if err != nil {
			return err
		}
		var next *Project
		if real != "" {
			next = &Project{Folder: real, Cage: c, Quiet: h.quietly(id)}
			if old != nil {
				next.Quiet, next.Shut = old.Quiet, old.Shut
			}
			if old != nil && within(old.Folder, real) && within(real, old.Folder) {
				next.Cage = old.Cage
			}
			if err := h.readyHeld(pl, next); err != nil {
				if old == nil || old.Cage != next.Cage {
					h.letGo(id, next)
				}
				return notYours(id, h.Log, err)
			}
		}
		on := r.on()
		if on {
			r.halt(Starting)
		}
		if err := h.setProject(id, next); err != nil {
			return err
		}
		if old != nil && (next == nil || old.Cage != next.Cage) {
			if err := h.letGo(id, old); err != nil {
				h.Log.Print(id + ": project folder: " + err.Error())
			}
		}
		if old != nil && next == nil {
			if err := h.afterwards(id, old); err != nil {
				h.Log.Print(id + ": project folder: " + err.Error())
			}
		}
		if next != nil {
			h.shutToo(id, next)
		}
		if on {
			if err := h.Start(id, ""); err != nil {
				r.set(Stopped, "", "")
				return err
			}
		}
		return nil
	})
}

func notYours(id string, log *Log, err error) error {
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}
	log.Print(id + ": project folder: " + err.Error())
	return problem("这个文件夹不归你管，多半是管理员建的，所以改不了它的权限。在同一个盘里自己新建一个文件夹，把要用的文件复制进去，再选它。",
		"This folder is not yours to change, most likely because an administrator made it. Make a new folder on the same drive, copy the files into it, and choose that one.")
}

// readyHeld opens what the plugin's program may use, and tries whether the
// limit holds and the program can be read inside.
func (h *Hub) readyHeld(pl *plugin.Plugin, p *Project) error {
	room, err := h.opt.Fence.Room(p.Cage)
	if err != nil {
		return err
	}
	p.Room = room
	if err := os.MkdirAll(h.dataOf(pl.ID), 0o700); err != nil {
		return err
	}
	if _, err := h.opt.Fence.Open(p.Cage, h.dataOf(pl.ID)); err != nil {
		return err
	}
	exe, err := proc.Look(pl.Run.Command)
	if err != nil {
		return h.ready(pl.ID, p) // the page tells what is missing
	}
	exe, _ = proc.Direct(whole(exe), nil)
	if uv(exe) {
		return h.ready(pl.ID, p)
	}
	return h.ready(pl.ID, p, exe)
}

func uv(exe string) bool {
	n := strings.ToLower(strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)))
	return n == "uv" || n == "uvx"
}

// pythonFix undoes one thing: a folder that Python makes for temporary files
// is open to the user only, and so not to the cage that it runs in.
const pythonFix = `import os
_mkdir = os.mkdir
class mkdir: # an object, because up to 3.10 pathlib puts it in a class
    def __call__(self, path, mode=0o777, **more):
        return _mkdir(path, 0o777 if mode == 0o700 else mode, **more)
os.mkdir = mkdir()
`

// spec is how the plugin's program starts in the folder. Everything that it
// downloads, keeps and starts is in its room, so that nothing in there is ever
// used by programs outside.
func (h *Hub) heldSpec(pl *plugin.Plugin, p *Project, v plugin.Vars, env map[string]string) (s proc.Spec, err error) {
	now := *p
	err = h.readyHeld(pl, &now)
	if err != nil {
		err = notYours(pl.ID, h.Log, err)
	}
	h.trouble(pl.ID, err)
	if err != nil {
		return s, err
	}
	if err := h.store.Update(pl.ID, func(c *PluginConfig) {
		if c.Project != nil && c.Project.Cage == now.Cage {
			now.Quiet = c.Project.Quiet
			c.Project = &now
		}
	}); err != nil {
		return s, err
	}
	base := h.base(pl.ID, &now)
	// Programs in the cage can put links in there, so names are only ever
	// used under the folder.
	root, err := os.OpenRoot(base)
	if err != nil {
		return s, err
	}
	defer root.Close()
	home := h.home(pl.ID, &now)
	if err := root.MkdirAll("py", 0o755); err != nil {
		return s, err
	}
	name, fix := h.binOf(&now), ""
	if !onMac {
		fix = pythonFix
	}
	if err := root.WriteFile("py/sitecustomize.py", []byte(fix+bin.Python(now.Folder, name, false)), 0o644); err != nil {
		return s, err
	}
	if err := root.MkdirAll("node", 0o755); err != nil {
		return s, err
	}
	if err := root.WriteFile("node/guard.js", []byte(bin.Node(now.Folder, name)), 0o644); err != nil {
		return s, err
	}
	// The plugin's folder is not open to the cage, so it gets a copy.
	if err := root.RemoveAll("plugin"); err != nil {
		return s, err
	}
	if err := copyInto(root, "plugin", pl.Dir); err != nil {
		return s, err
	}
	v.Dir = filepath.Join(base, "plugin")
	v.Settings = maps.Clone(v.Settings)
	if declares(pl, folderSetting) {
		if v.Settings == nil {
			v.Settings = map[string]string{}
		}
		v.Settings[folderSetting] = now.Folder
	}
	c, err := v.ExpandCommand(*pl.Run)
	if err != nil {
		return s, err
	}
	exe, err := proc.Look(c.Command)
	if err != nil {
		return s, err
	}
	exe = whole(exe)
	if uv(exe) {
		if exe, err = copyUV(root, base, exe); err != nil {
			return s, err
		}
	}
	// What it writes without saying where goes into the project, unless it
	// needs files that lie in its own folder.
	if pl.Run.Cwd == "" && !slices.ContainsFunc(c.Args, func(a string) bool { _, err := os.Stat(filepath.Join(pl.Dir, a)); return a != "" && err == nil }) {
		c.Cwd = now.Folder
	}
	at := func(n ...string) string { return filepath.Join(append([]string{base}, n...)...) }
	maps.Copy(env, moved(home, h.exchange(pl.ID, &now)))
	maps.Copy(env, map[string]string{
		"UV_CACHE_DIR": at("cache", "uv"), "UV_PYTHON_INSTALL_DIR": at("cache", "python"), "UV_TOOL_DIR": at("cache", "tools"), "UV_PYTHON_PREFERENCE": "only-managed", "UV_NO_CONFIG": "1",
		"npm_config_cache": at("cache", "npm"), "npm_config_prefix": at("cache", "node"),
	})
	env["PYTHONPATH"] = at("py")
	maps.Copy(env, c.Env)
	preload(env, at("node", "guard.js"))
	if !onMac && usesNode(exe) {
		if err := nodeFix(root, base, env); err != nil {
			return s, err
		}
	}
	return proc.Spec{Command: exe, Args: c.Args, Dir: c.Cwd, Env: env, Enter: func(x *exec.Cmd) (func(), error) { return h.opt.Fence.Enter(now.Cage, x) }}, nil
}

func usesNode(exe string) bool {
	n := strings.ToLower(strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)))
	return slices.Contains([]string{"node", "npx", "npm", "pnpm", "pnpx", "yarn"}, n)
}

// nodeFix lets Node.js talk with the programs that it starts, see the package
// pipes. The helper is a copy of this program, which the cage cannot read
// where it is.
func nodeFix(root *os.Root, base string, env map[string]string) error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(me)
	if err != nil {
		return err
	}
	if err := root.WriteFile("node/pipes.js", pipes.Script, 0o644); err != nil {
		return err
	}
	helper := "node/pipes.exe"
	if err := root.WriteFile(helper, b, 0o755); err != nil {
		// One from before may still end. What is there will do.
		if i, e := root.Stat(helper); e != nil || i.Size() != int64(len(b)) {
			return err
		}
	}
	env["AXONPORT_PIPES"] = filepath.Join(base, filepath.FromSlash(helper))
	preload(env, filepath.Join(base, "node", "pipes.js"))
	return nil
}

// preload has Node.js run a file before anything else.
func preload(env map[string]string, file string) {
	env["NODE_OPTIONS"] = strings.TrimSpace(env["NODE_OPTIONS"] + ` --require="` + filepath.ToSlash(file) + `"`)
}

// guarded says whether a program is one that the guards of the package bin get
// into, as far as its command tells.
func guarded(command string) bool {
	n := strings.ToLower(strings.TrimSuffix(filepath.Base(command), filepath.Ext(command)))
	return uv(command) || usesNode(command) || n == "py" || strings.HasPrefix(n, "python")
}

// trouble keeps what went wrong for the page, or forgets it.
func (h *Hub) trouble(id string, err error) {
	h.projects.mu.Lock()
	defer h.projects.mu.Unlock()
	delete(h.projects.last, id)
	var p *plugin.Problem
	if errors.As(err, &p) {
		h.projects.last[id] = p.Say
	} else if err != nil {
		h.projects.last[id] = plugin.Text{"zh": "没做成：" + err.Error(), "en": "This did not work: " + err.Error()}
	}
}

// copyInto copies the files under dir to a name in root. Links are left out.
func copyInto(root *os.Root, name, dir string) error {
	from, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer from.Close()
	return fs.WalkDir(from.FS(), ".", func(n string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := name
		if n != "." {
			to += "/" + n
		}
		switch {
		case d.IsDir():
			return root.MkdirAll(to, 0o755)
		case !d.Type().IsRegular():
			return nil
		}
		b, err := fs.ReadFile(from.FS(), n)
		if err != nil {
			return err
		}
		return root.WriteFile(to, b, 0o755)
	})
}

// copyUV puts uv where the cage can read it: it is installed in the user's own
// folders. It is two programs, and one looks for the other beside it.
func copyUV(root *os.Root, base, exe string) (string, error) {
	if err := root.MkdirAll("bin", 0o755); err != nil {
		return "", err
	}
	for _, n := range []string{"uv", "uvx"} {
		n += filepath.Ext(exe)
		b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), n))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err := root.WriteFile("bin/"+n, b, 0o755); err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "bin", filepath.Base(exe)), nil
}

// inFolder says whether the program that a plugin runs now was started in its
// project folder.
func (h *Hub) inFolder(r *runner, p *plugin.Plugin) bool {
	pr := h.heldIn(p)
	r.mu.Lock()
	defer r.mu.Unlock()
	return pr != nil && r.backend != nil && r.cage == pr.Cage
}

// SetQuiet says whether tools that the plugin wants to ask about may do their
// work in the folder without a question.
func (h *Hub) SetQuiet(id string, on bool) error {
	pl := h.plug(id)
	if pl == nil || h.heldIn(pl) == nil {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	return h.store.Update(id, func(c *PluginConfig) {
		if c.Project != nil {
			now := *c.Project
			now.Quiet = on
			c.Project = &now
		}
	})
}

// heldNote tells the AI where the plugin can work.
func (h *Hub) heldNote(p *plugin.Plugin) string {
	pr := h.heldIn(p)
	if pr == nil {
		return ""
	}
	return "On this computer the program behind these tools is kept in one project folder: " + pr.Folder + ". Use full paths in that folder for every file. " +
		holder() + " refuses to write anywhere else" + about(pr) + ". If something outside is refused, do not look for another way: " +
		"tell the user which file is needed, and they can copy it into the folder. " + h.binNote(pr)
}

// binNote tells an AI that nothing is deleted in the project folder.
func (h *Hub) binNote(p *Project) string {
	return "You may not delete anything in this folder. Move what is no longer needed to the folder " + filepath.Join(p.Folder, h.binOf(p)) +
		", which only the user empties; code that deletes a file moves it there as well, and commands that delete are refused. " +
		"Nothing keeps an older version of a file that you save over, so save changes to a file of the user's under a new name."
}

// heldView is the project folder of such a plugin for the page.
func (h *Hub) heldView(r *runner, p *plugin.Plugin) *ProjectView {
	ok, why := h.holdable(p)
	if !ok && why == "" {
		return nil
	}
	v := &ProjectView{Kind: "plugin", State: "none", Why: why}
	if !ok {
		return v
	}
	h.projects.mu.Lock()
	v.Busy, v.Problem = h.projects.busy[p.ID], h.projects.last[p.ID]
	h.projects.mu.Unlock()
	pr := h.store.Plugin(p.ID).Project
	if pr == nil {
		v.Others = h.others(p.ID)
		return v
	}
	v.Shut = pr.Shut
	v.Folder, v.Sees, v.State, v.Left, v.Closed, v.Quiet = pr.Folder, pr.Sees, "closed", pr.Left, pr.Closed, pr.Quiet
	if h.inFolder(r, p) {
		v.State = "open"
	}
	v.Bin = h.bin(pr)
	v.Bin.Loose = !guarded(p.Run.Command)
	return v
}

// others lists the project folders of other plugins, to choose one again.
func (h *Hub) others(id string) (out []string) {
	for o, p := range h.projectsNow() {
		if o != id && !slices.Contains(out, p.Folder) {
			out = append(out, p.Folder)
		}
	}
	slices.Sort(out)
	return out
}

// lacks turns the name of a program that the cage cannot read into words.
func lacks(exe string) error {
	return problem("它要用的程序装在只有你自己能打开的文件夹里（"+exe+"），关进去就用不了。"+by("把那个程序装给「所有用户」", "把它改装到大家都能用的地方：软件放进「应用程序」，命令行的用 Homebrew 装")+"，再选一次文件夹。",
		fmt.Sprintf("The program that it needs is in a folder that only you can open (%s), so it cannot be used in there. %s, then choose the folder again.", exe,
			by("Install that program for all users", "Put it where everybody can use it: an app in Applications, a command from Homebrew")))
}
