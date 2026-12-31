package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hub.local/internal/bin"
	"hub.local/internal/blender"
	"hub.local/internal/brand"
	"hub.local/internal/cage"
	"hub.local/internal/plugin"
)

// mine says whether a Blender may be used for the project. One in the project
// folder or in our own data may not: programs in the cage can write there, and
// we read the settings that lie beside it.
func (h *Hub) mine(p *Project, exe string) bool {
	real := whole(exe)
	return blender.Is(exe) && !within(real, p.Folder) && !within(real, whole(h.opt.DataDir))
}

// program is the Blender for the project. One that was seen once is remembered,
// because a portable one can only be seen while it runs. With search it looks
// in the usual places now, and else at most once a minute, on the side.
func (h *Hub) program(id string, p *Project, search bool) string {
	if h.mine(p, p.Program) {
		return p.Program
	}
	for _, b := range h.loose() {
		if h.mine(p, b.Exe) {
			h.useBlender(id, p, b.Exe)
			return b.Exe
		}
	}
	find := func() string {
		exe := h.projects.installed(func(exe string) bool { return h.mine(p, exe) })
		if exe != "" {
			h.useBlender(id, p, exe)
		}
		return exe
	}
	if search {
		return find()
	}
	h.projects.mu.Lock()
	due := time.Since(h.projects.looked) > time.Minute
	if due {
		h.projects.looked = time.Now()
	}
	h.projects.mu.Unlock()
	if due {
		go find()
	}
	return ""
}

func (h *Hub) useBlender(id string, p *Project, exe string) {
	h.store.Update(id, func(c *PluginConfig) {
		if c.Project != nil && c.Project.Cage == p.Cage && c.Project.Program != exe {
			now := *c.Project
			now.Program = exe
			c.Project = &now
		}
	})
}

// SetProgram takes the Blender that the user points to, or the folder that it
// is in.
func (h *Hub) SetProgram(id, path string) error {
	p := h.store.Plugin(id).Project
	if p == nil || !h.projectable(id) {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	exe := blender.At(strings.Trim(strings.TrimSpace(path), `"`))
	if !filepath.IsAbs(exe) || !blender.Is(exe) {
		return problem(by("这个文件夹里没有 Blender。要选 blender.exe 所在的那个文件夹。", "这不是 Blender。在「应用程序」里选 Blender。"), by("There is no Blender in this folder. Choose the one that blender.exe is in.", "This is not Blender. Choose Blender in Applications."))
	}
	if !h.mine(p, exe) {
		return problem("项目文件夹里的 Blender 不能用，AI 改得了它。换一个放在别处的。", "A Blender in the project folder cannot be used, because the AI could change it. Choose one somewhere else.")
	}
	h.useBlender(id, p, exe)
	return nil
}

// loose lists the Blenders that no cage holds, as the user opens them.
func (h *Hub) loose() []blender.Open {
	return slices.DeleteFunc(h.projects.opened(), func(b blender.Open) bool { return h.opt.Fence.Holds("", b.PID) })
}

// held is the Blender that runs in the project folder.
func (h *Hub) held(p *Project) *blender.Open {
	for _, b := range h.projects.opened() {
		if h.opt.Fence.Holds(p.Cage, b.PID) {
			return &b
		}
	}
	return nil
}

// OpenProject starts Blender in the project folder, with one of the files there
// or without.
func (h *Hub) OpenProject(id, file string) error {
	p := h.store.Plugin(id).Project
	if p == nil || !h.projectable(id) {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	if h.program(id, p, true) == "" {
		return noBlender()
	}
	if err := h.scene(p, file); err != nil {
		return err
	}
	switch who, err := h.opt.Fence.Port(p.Cage, h.port(id)); {
	case err != nil:
		return err
	case who == cage.Inside || h.held(p) != nil:
		return problem("项目文件夹里的 Blender 已经开着了。", "The Blender in the project folder is open already.")
	case who == cage.Others:
		return problem("你自己打开的 Blender 还开着。点「搬进项目文件夹」，或者存好、关掉它再点这里。", "The Blender that you opened yourself is still open. Press Move it into the project folder, or save and close it first.")
	}
	return h.work(id, "start", func() error { return h.startBlender(id, file) })
}

func noBlender() error {
	return problem("没找到 Blender。点「选位置…」，"+by("选 blender.exe 所在的文件夹", "在「应用程序」里选 Blender")+"，以后就记住了。",
		"Blender was not found. Press Choose… and point to "+by("the folder that blender.exe is in", "Blender in Applications")+". It is remembered from then on.")
}

func (h *Hub) scene(p *Project, file string) error {
	if file == "" {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(file)) || !strings.EqualFold(filepath.Ext(file), ".blend") {
		return problem("只能打开项目文件夹里的 .blend 文件。", "Only .blend files in the project folder can be opened.")
	}
	if _, err := os.Stat(filepath.Join(p.Folder, filepath.FromSlash(file))); err != nil {
		return problem("这个文件不在了。", "This file is gone.")
	}
	return nil
}

// shaders is the size of what graphics drivers have kept in the home that
// Blender has in the cage. When that stays at nothing, every start is slow.
func shaders(home string) (size int64) {
	for _, d := range []string{"Local", "LocalLow", "Roaming"} {
		for _, maker := range []string{"NVIDIA", "NVIDIA Corporation", "AMD", "Intel"} {
			filepath.WalkDir(filepath.Join(home, "AppData", d, maker), func(_ string, e fs.DirEntry, err error) error {
				if err == nil && e.Type().IsRegular() {
					if i, err := e.Info(); err == nil {
						size += i.Size()
					}
				}
				return nil
			})
		}
	}
	return size
}

// startBlender does the work of OpenProject. It ends when the add-on in Blender
// answers, so that nothing starts a second one meanwhile.
func (h *Hub) startBlender(id, file string) error {
	p := h.store.Plugin(id).Project
	if p == nil {
		return errors.New("the project folder is gone")
	}
	exe := h.program(id, p, true)
	if exe == "" {
		return noBlender()
	}
	args := []string{exe}
	if file != "" {
		args = append(args, filepath.Join(p.Folder, filepath.FromSlash(file)))
	}
	now := *p
	var need []string
	if onMac { // one in the user's own folders cannot be read in there
		need = []string{exe}
	}
	if err := h.ready(id, &now, need...); err != nil {
		return err
	}
	now.Program, now.Scene = exe, file
	if err := h.store.Update(id, func(c *PluginConfig) { c.Project = &now }); err != nil {
		return err
	}
	// Settings that code in the cage could have changed are never used again.
	old, _ := filepath.Glob(filepath.Join(h.base(id, p), "home-*"))
	for _, d := range old {
		os.RemoveAll(d)
	}
	home, err := os.MkdirTemp(h.base(id, p), "home-")
	if err != nil {
		return err
	}
	if from := blender.Settings(exe, appData()); from != "" {
		if err := blender.Copy(from, home); err != nil {
			return err
		}
	}
	fix := filepath.Join(home, "scripts", "startup")
	if err := os.MkdirAll(fix, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(fix, "axonport_folder.py"), []byte(pythonFix+bin.Python(p.Folder, h.binOf(p), true)+"def register():\n    pass\ndef unregister():\n    pass\n"), 0o644); err != nil {
		return err
	}
	if _, err := h.opt.Fence.Open(p.Cage, home); err != nil {
		return err
	}
	cache := h.cache(id, p)
	env := moved(h.home(id, p), h.exchange(id, p))
	env["BLENDER_USER_RESOURCES"] = home
	if !onMac {
		delete(env, "HOME")
		env["OPTIX_CACHE_PATH"], env["CUDA_CACHE_PATH"] = filepath.Join(cache, "optix"), filepath.Join(cache, "cuda")
	}
	// Python that Blender starts is to know it as well.
	py := filepath.Join(home, "axonport")
	if err := os.MkdirAll(py, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(py, "sitecustomize.py"), []byte(pythonFix+bin.Python(p.Folder, h.binOf(p), false)), 0o644); err != nil {
		return err
	}
	env["PYTHONPATH"] = py
	pid, err := h.opt.Fence.Start(p.Cage, args, p.Folder, env)
	if err != nil {
		return err
	}
	if err := h.store.Update(id, func(c *PluginConfig) {
		if c.Project != nil {
			now := *c.Project
			now.Guarded = true
			c.Project = &now
		}
	}); err != nil {
		return err
	}
	kept := ""
	if !onMac {
		kept = fmt.Sprintf("; the graphics driver kept %d MB from the last times", shaders(h.home(id, p))>>20)
	}
	h.Log.Print(fmt.Sprintf("%s: started in the project folder, process %d%s", id, pid, kept))
	seen := false
	for end := time.Now().Add(90 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if who, err := h.opt.Fence.Port(p.Cage, h.port(id)); err == nil && who == cage.Inside {
			break
		}
		runs := h.held(p) != nil
		if seen = seen || runs; seen && !runs {
			return problem("Blender 刚打开就关了。再试一次；还不行的话，平时那样打开看看它报什么错。", "Blender closed right after it was opened. Try again, and if that does not help, open it the usual way to see what it says.")
		}
		if time.Now().After(end) {
			if !runs {
				return problem("Blender 没打开。再试一次。", "Blender did not open. Try again.")
			}
			return problem("Blender 打开了，但里面的 MCP 插件没连上。在 Blender 里按 N 打开侧栏，进 MCP for Blender 那一页，点连接。", "Blender is open, but the MCP add-on in it is not connected. In Blender press N, open the MCP for Blender tab and connect.")
		}
	}
	// The plugin is what the AI talks to. One that runs already may still hold
	// on to the Blender that was open before, and fail once.
	if r, err := h.runner(id); err == nil && h.store.Plugin(id).Approved != "" {
		if r.on() {
			r.halt(Starting)
		}
		if err := h.Start(id, ""); err != nil {
			r.set(Stopped, "", "")
		}
	}
	return nil
}

// MoveIn closes the Blender that the user opened, the way its own cross does,
// and opens its file again in the project folder. Blender asks them about work
// that is not saved, and nothing happens when they say no there.
func (h *Hub) MoveIn(id string) error {
	p := h.store.Plugin(id).Project
	if p == nil || !h.projectable(id) {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	l := h.loose()
	switch {
	case len(l) == 0:
		return problem("没看到你自己打开的 Blender。", "There is no Blender that you opened yourself.")
	case len(l) > 1:
		return problem("你开着好几个 Blender，不知道搬哪一个。先关到只剩一个。", "Several Blenders are open. Close all but the one to move.")
	case h.held(p) != nil:
		return problem("项目文件夹里已经开着一个 Blender，先关掉一个。", "A Blender is open in the project folder already. Close one of them first.")
	}
	b := l[0]
	if h.mine(p, b.Exe) {
		h.useBlender(id, p, b.Exe)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	err := h.work(id, "move", func() error {
		defer cancel()
		if err := h.projects.leave(b.PID); err != nil {
			h.Log.Print(id + ": closing Blender: " + err.Error())
			return problem("关不了这个 Blender，它可能是用管理员身份打开的。你自己存好、关掉它，再点「在文件夹里打开 Blender」。", "This Blender could not be asked to close. It may run as administrator. Save and close it yourself, then start it in the folder.")
		}
		file := b.File
		for {
			l := h.projects.opened()
			i := slices.IndexFunc(l, func(o blender.Open) bool { return o.PID == b.PID })
			if i < 0 {
				break
			}
			if l[i].File != "" {
				file = l[i].File // it may be saved under another name first
			}
			select {
			case <-ctx.Done():
				return problem("没搬：你的 Blender 还开着。", "Nothing was moved: your Blender is still open.")
			case <-time.After(300 * time.Millisecond):
			}
		}
		h.projects.mu.Lock()
		h.projects.busy[id] = "start"
		delete(h.projects.stop, id)
		h.projects.mu.Unlock()
		scene, copied, err := bring(p.Folder, file)
		if err != nil {
			return err
		}
		if err := h.startBlender(id, scene); err != nil {
			return err
		}
		h.projects.mu.Lock()
		defer h.projects.mu.Unlock()
		switch {
		case copied:
			h.projects.note[id] = plugin.Text{"zh": "原来的文件没动：" + file + "。现在打开的是复制进项目文件夹的一份：" + scene + "。贴图要是单独的文件，也要自己复制进来。",
				"en": "The original was not touched: " + file + ". What is open now is a copy in the project folder: " + scene + ". Textures in files of their own have to be copied as well."}
		case file == "":
			h.projects.note[id] = plugin.Text{"zh": "没认出刚才开的是哪个文件，所以打开了空的。", "en": "It could not be told which file was open, so an empty one was opened."}
		}
		return nil
	})
	if err != nil {
		cancel()
		return err
	}
	h.projects.mu.Lock()
	h.projects.stop[id] = cancel
	h.projects.mu.Unlock()
	return nil
}

// StopMove gives up waiting for the user's Blender to close.
func (h *Hub) StopMove(id string) {
	h.projects.mu.Lock()
	defer h.projects.mu.Unlock()
	if f := h.projects.stop[id]; f != nil {
		f()
	}
}

// bring gives the name of a .blend file in the project folder. One that lies
// elsewhere stays as it is, and a copy is made here under a name that is free.
func bring(folder, file string) (scene string, copied bool, err error) {
	if file == "" || !strings.EqualFold(filepath.Ext(file), ".blend") {
		return "", false, nil
	}
	real := whole(file)
	if _, err := os.Stat(real); err != nil {
		return "", false, nil
	}
	if within(real, folder) {
		rel, err := filepath.Rel(folder, real)
		return filepath.ToSlash(rel), false, err
	}
	ext := filepath.Ext(real)
	base := strings.TrimSuffix(filepath.Base(real), ext)
	for i := 1; i < 1000; i++ {
		name := base + ext
		if i > 1 {
			name = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		to := filepath.Join(folder, name)
		if equal(real, to) {
			return name, true, nil
		}
		err := duplicate(real, to)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return name, true, err
	}
	return "", false, errors.New("too many copies of " + base)
}

func equal(a, b string) bool {
	i, err1 := os.Lstat(a)
	j, err2 := os.Lstat(b)
	if err1 != nil || err2 != nil || !j.Mode().IsRegular() || i.Size() != j.Size() {
		return false
	}
	f, err1 := os.Open(a)
	g, err2 := os.Open(b)
	if err1 != nil || err2 != nil {
		return false
	}
	defer f.Close()
	defer g.Close()
	x, y := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		n, err := io.ReadFull(f, x)
		m, _ := io.ReadFull(g, y)
		if n != m || !bytes.Equal(x[:n], y[:m]) {
			return false
		}
		if err != nil {
			return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		}
	}
}

func duplicate(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		os.Remove(to)
	}
	return err
}

// settled waits until nothing is being done with the folder, and gives what
// went wrong with the last step.
func (h *Hub) settled(ctx context.Context, id string) (plugin.Text, error) {
	for {
		h.projects.mu.Lock()
		busy, last := h.projects.busy[id], h.projects.last[id]
		h.projects.mu.Unlock()
		if busy == "" {
			return last, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// last is the .blend file that was opened last, if it is still there.
func (h *Hub) last(p *Project) string {
	if h.scene(p, p.Scene) != nil {
		return ""
	}
	return p.Scene
}

// Launch is for the shortcut on the desktop: it opens Blender in the project
// folder, or brings the one that is open there to the front.
func (h *Hub) Launch(ctx context.Context, id string) error {
	if p := h.store.Plugin(id).Project; p != nil {
		if b := h.held(p); b != nil {
			blender.Front(b.PID)
			return nil
		}
		if err := h.OpenProject(id, h.last(p)); err != nil {
			return err
		}
	} else {
		return problem("还没选项目文件夹。", "No project folder is chosen yet.")
	}
	if t, err := h.settled(ctx, id); err != nil {
		return err
	} else if t != nil {
		return &plugin.Problem{Say: t}
	}
	return nil
}

// wakes is how long a call waits for Blender. AI programs give up after a
// minute or so.
const wakes = 45 * time.Second

// wake opens Blender in the project folder when an AI needs it and none is
// open. It returns why the call cannot go on, for the AI.
func (h *Hub) wake(ctx context.Context, id string, from Connection) string {
	p := h.store.Plugin(id).Project
	if p == nil || !h.projectable(id) {
		return ""
	}
	if r, err := h.runner(id); err != nil || !r.on() {
		return "" // switched off by the user
	}
	idle := func() bool {
		who, err := h.opt.Fence.Port(p.Cage, h.port(id))
		return err == nil && who == cage.Free
	}
	h.projects.mu.Lock()
	starting := h.projects.busy[id] == "start" // the plugin starts anew with it, and could not answer yet
	h.projects.mu.Unlock()
	if !idle() && !starting {
		return ""
	}
	const soon = "Blender is being opened on the user's computer, which can take a minute. This call was not made. Try it again in half a minute."
	ctx, cancel := context.WithTimeout(ctx, wakes)
	defer cancel()
	began, file := time.Now(), ""
	for {
		if _, err := h.settled(ctx, id); err != nil {
			return soon
		}
		if p = h.store.Plugin(id).Project; p == nil || !idle() {
			return ""
		}
		if h.held(p) != nil {
			return "Blender is open in the project folder, but the MCP add-on in it is not connected. Ask the user to press N in Blender, open the MCP for Blender tab and connect. This call was not made."
		}
		if len(h.loose()) > 0 {
			return fmt.Sprintf("The user has a Blender open that is not connected and that is not held in the project folder. Ask them to open the Blender page of %s and to press the button that moves it into the project folder. This call was not made.", brand.Name)
		}
		file = h.last(p)
		err := h.OpenProject(id, file)
		if err == errBusy { // another call was faster
			continue
		}
		args, _ := json.Marshal(map[string]string{"file": file, "folder": p.Folder})
		e := Entry{ID: newID(), Time: began.UnixMilli(), Plugin: id, Tool: by("blender.exe", "Blender"), From: from.Name, Args: string(args), Decision: "wake"}
		h.calls.put(e)
		done := func(status, detail string) {
			e.Took, e.Status, e.Detail, e.Args = time.Since(began).Seconds(), status, detail, ""
			h.calls.put(e)
		}
		const sorry = "Blender could not be opened on the user's computer: %s Ask the user. This call was not made."
		if err != nil {
			done("error", err.Error())
			return fmt.Sprintf(sorry, err)
		}
		t, err := h.settled(ctx, id)
		switch {
		case err != nil: // it goes on without this call
			done("ok", "")
			return soon
		case t != nil:
			done("error", t["en"])
			return fmt.Sprintf(sorry, t["en"])
		}
		done("ok", "")
		return ""
	}
}
