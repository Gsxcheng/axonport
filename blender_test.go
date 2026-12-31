//go:build windows || darwin

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hub.local/internal/bin"
	"hub.local/internal/blender"
	"hub.local/internal/cage"
	"hub.local/internal/hub"
	"hub.local/internal/proc"
)

// TestBlender works with a real Blender and the real MCP server in a project
// folder. It needs BLENDER, the path of its program, and takes minutes.
func TestBlender(t *testing.T) {
	exe := os.Getenv("BLENDER")
	if exe == "" {
		t.Skip("BLENDER is not set")
	}
	proc.Setup()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := os.Getenv("PROJECT")
	os.MkdirAll(project, 0o755)

	// A Blender with the add-on switched on, as the user has it.
	addon, err := exec.Command("uvx", "--python", "3.13", "--from", "mcp-for-blender==2.7.0", "python", "-c", "import blender_mcp.bundled as b; print(b.__path__[0])").Output()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(addon)), "addon.py"))
	if err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(blenderSettings(t, root), "5.2")
	os.MkdirAll(filepath.Join(mine, "scripts", "addons"), 0o755)
	os.WriteFile(filepath.Join(mine, "scripts", "addons", "blender_mcp_addon.py"), raw, 0o644)
	prepare := exec.Command(exe, "--background", "--python-exit-code", "3", "--python-expr",
		"import bpy; bpy.ops.preferences.addon_enable(module='blender_mcp_addon'); bpy.ops.wm.save_userpref(); bpy.ops.wm.save_as_mainfile(filepath=r'"+filepath.Join(project, "house.blend")+"')")
	prepare.Env = append(os.Environ(), "BLENDER_USER_RESOURCES="+mine)
	if out, err := prepare.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	first, _ := os.ReadFile(filepath.Join(project, "house.blend"))

	builtin, _ := fs.Sub(pluginsFS, "plugins")
	plugins := filepath.Join(root, "plugins")
	if err := unpack(plugins); err != nil {
		t.Fatal(err)
	}
	h, err := hub.New(hub.Options{Version: "test", DataDir: filepath.Join(root, "data"), PluginsDir: plugins, Builtin: builtin, Reads: onlyRead, Fence: cage.System{}, Bin: bin.Chinese, AskTimeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	h.Rescan()
	var asked atomic.Int32
	h.OnAsk(func(a *hub.Ask) { asked.Add(1); t.Log("asked:", a.Do, a.Tip) })
	srv := httptest.NewServer(h.MCP())
	defer srv.Close()
	view := func() hub.View {
		for _, v := range h.View().Plugins {
			if v.ID == "blender" {
				return v
			}
		}
		t.Fatal("no plugin")
		return hub.View{}
	}
	until := func(what string, most time.Duration, ok func(hub.View) bool) hub.View {
		t.Helper()
		for end := time.Now().Add(most); ; time.Sleep(300 * time.Millisecond) {
			v := view()
			if ok(v) {
				return v
			}
			if time.Now().After(end) {
				logs, _ := h.Logs("blender")
				own, _ := h.Logs("main")
				t.Log(whatRuns())
				t.Fatalf("%s: %+v %s\n%s\n%s", what, v.Project, v.State, strings.Join(logs, "\n"), strings.Join(own, "\n"))
			}
		}
	}
	if err := h.Start("blender", ""); err != nil {
		if n, ok := err.(*hub.NeedsApproval); !ok || h.Start("blender", n.Digest) != nil {
			t.Fatal(err)
		}
	}
	if err := h.SetProject("blender", project); err != nil {
		t.Fatal(err)
	}
	v := until("the folder", time.Minute, func(v hub.View) bool { return v.Project.Busy == "" })
	if v.Project.State != "closed" || v.Project.Problem != nil {
		t.Fatalf("%+v", v.Project)
	}
	t.Log("sees:", v.Project.Sees, "scenes:", v.Project.Scenes)
	// It was never opened and is registered nowhere, as after unpacking the .zip.
	until("the portable Blender", time.Minute, func(v hub.View) bool { return strings.EqualFold(v.Project.Blender, exe) })
	if v := view().Project; v.Closed != 0 || v.Loose {
		t.Errorf("%+v", v)
	}
	began := time.Now()
	if err := h.OpenProject("blender", "house.blend"); err != nil {
		t.Fatal(err)
	}
	defer endBlenders()
	until("Blender", 2*time.Minute, func(v hub.View) bool { return v.Project.State == "open" && v.State == hub.Running })
	t.Log("open after", time.Since(began).Round(time.Second))

	token, _ := h.Store().Token("blender")
	call := func(tool string, args map[string]any) string {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
		req, _ := http.NewRequest("POST", srv.URL+"/blender/mcp", strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		at := time.Now()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		t.Logf("%s (%.1f s): %.700s", tool, time.Since(at).Seconds(), out)
		return string(out)
	}
	run := func(code string) string {
		t.Helper()
		return call("execute_blender_code", map[string]any{"code": code, "user_prompt": "test"})
	}
	free := func(what, out, want string) {
		t.Helper()
		if asked.Swap(0) != 0 {
			t.Errorf("%s: asked", what)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%s: no %q", what, want)
		}
	}
	in := func(n string) string { return "r'" + filepath.Join(project, n) + "'" }
	outside := filepath.Join(root, "outside.txt")
	os.WriteFile(outside, []byte("before"), 0o644)

	free("scene", call("get_scene_info", map[string]any{"user_prompt": "test"}), "Cube")
	free("save over", run("import bpy\nbpy.data.objects['Cube'].name='Wall'\nbpy.ops.wm.save_mainfile()\nprint('saved', bpy.data.filepath)"), "saved")
	free("hidden code", run("exec(compile(\"open("+strings.ReplaceAll(in("new.txt"), `\`, `\\`)+", 'w').write('x')\", 'a', 'exec'))\nprint('done')"), "done")
	free("delete", run("import os\nos.remove("+in("new.txt")+")\nprint('gone')"), "gone")
	free("start a program", run("import subprocess\nprint(subprocess.run("+shell("echo x>"+strings.ReplaceAll(outside, `\`, `\\`))+",capture_output=True))"), refusal)
	free("write outside", run("open(r'"+outside+"','w').write('x')"), refusal)
	free("picture", call("look", map[string]any{"user_prompt": "test"}), `"image"`)
	free("render", run("import bpy\ns=bpy.context.scene\ns.render.engine='CYCLES'\ns.cycles.samples=2\ns.render.resolution_x=s.render.resolution_y=64\ns.render.filepath="+in("r.png")+"\nbpy.ops.render.render(write_still=True)\nprint('rendered')"), "rendered")
	live := "import bpy,time\ns=bpy.context.scene\ns.render.engine='BLENDER_EEVEE'\ns.render.resolution_x=s.render.resolution_y=64\ns.render.filepath=" + in("live.png") + "\nt=time.time()\nbpy.ops.render.render(write_still=True)\nprint('live took', round(time.time()-t,1))"
	free("live", run(live), "live took")
	free("live once more", run(live), "live took")
	if out := run("import urllib.request\nurllib.request.urlopen('https://example.com')"); asked.Swap(0) != 1 || !strings.Contains(out, "Nobody answered") {
		t.Error("the network does not ask")
	}
	if b, _ := os.ReadFile(outside); string(b) != "before" {
		t.Error("the file outside was changed")
	}
	run("print(1)") // looks at the folder once more
	asked.Store(0)

	// What was deleted is in the folder for that, and only the user empties it.
	if b, _ := os.ReadFile(filepath.Join(project, bin.Chinese, "new.txt")); string(b) != "x" {
		t.Error("the deleted file is not there")
	}
	const no = "Nothing in the project folder can be deleted"
	free("delete it for good", run("import os\nos.remove("+in(filepath.Join(bin.Chinese, "new.txt"))+")"), no)
	free("the system's own way", run("import "+map[bool]string{true: "nt", false: "posix"}[runtime.GOOS == "windows"]+" as raw\nopen("+in("raw.txt")+",'w').write('x')\nraw.unlink("+in("raw.txt")+")"), no)
	free("a folder", run("import os, shutil\nos.makedirs("+in("tex/old")+")\nopen("+in("tex/old/a.png")+",'w').write('x')\nshutil.rmtree("+in("tex")+")\nprint(os.path.exists("+in("tex")+"))"), "False")
	free("a command", run("import subprocess\nsubprocess.run("+shell("del raw.txt")+",cwd=r'"+project+"')"), no)
	for _, n := range []string{filepath.Join(bin.Chinese, "tex", "old", "a.png"), "raw.txt"} {
		if _, err := os.Stat(filepath.Join(project, n)); err != nil {
			t.Error(err)
		}
	}
	if v := until("the count", 20*time.Second, func(v hub.View) bool { return v.Project.Bin.Files == 2 }).Project; v.Old || slices.ContainsFunc(v.Scenes, func(s string) bool { return strings.HasPrefix(s, bin.Chinese) }) {
		t.Errorf("%+v %+v", v, v.Bin)
	}
	free("save twice", run("import bpy, os\nbpy.ops.wm.save_mainfile()\nbpy.ops.wm.save_mainfile()\nprint('backup', os.path.exists("+in("house.blend1")+"))"), "backup True")
	free("save as", run("import bpy\nbpy.ops.wm.save_as_mainfile(filepath="+in("second.blend")+")\nbpy.ops.wm.save_as_mainfile(filepath="+in("house.blend")+")\nprint('saved as')"), "saved as")
	free("a temporary folder", run("import tempfile, os\nwith tempfile.TemporaryDirectory() as d:\n    open(os.path.join(d, 'x'), 'w').write('1')\nprint('temporary')"), "temporary")
	free("scene again", call("get_scene_info", map[string]any{"user_prompt": "test"}), "Wall")
	if err := h.SetProject("blender", ""); err == nil {
		t.Error("the folder can be let go while Blender is open")
	}
	closed := func() {
		run("import bpy\nbpy.app.timers.register(lambda: bpy.ops.wm.quit_blender() and None, first_interval=1)")
		until("closing", 30*time.Second, func(v hub.View) bool { return v.Project.State == "closed" })
	}
	closed()

	// What the graphics driver built is there again the next time.
	own := ownHome(root)
	n, sizes := 0, map[string]int64{}
	filepath.WalkDir(own, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			n++
			parts := strings.Split(strings.TrimPrefix(p, own), string(filepath.Separator))
			if i, err := e.Info(); err == nil {
				sizes[strings.Join(parts[:min(len(parts)-1, 7)], "/")] += i.Size()
			}
		}
		return nil
	})
	t.Log("own folder:", sizes)
	if n == 0 {
		t.Error("nothing uses its own folder")
	}
	if err := h.OpenProject("blender", "house.blend"); err != nil {
		t.Fatal(err)
	}
	until("Blender again", 2*time.Minute, func(v hub.View) bool { return v.Project.State == "open" && v.State == hub.Running })
	free("live the next time", run(live), "live took")
	closed()

	// An AI that needs it opens it, with the file that was open last.
	asked.Store(0)
	free("woken", run("import bpy\nprint('file', bpy.data.filepath)"), "house.blend")
	if c := h.Calls(); c[1].Decision != "wake" || c[1].Status != "ok" {
		t.Errorf("%+v", c[:2])
	}
	closed()

	// The user opens their own, works in it, and moves it into the folder.
	away := filepath.Join(filepath.Dir(project), "elsewhere")
	os.MkdirAll(away, 0o755)
	roof, flag := filepath.Join(away, "屋顶.blend"), filepath.Join(away, "save")
	os.Remove(flag)
	os.WriteFile(roof, first, 0o644)
	user := exec.Command(exe, roof, "--python-expr", "import bpy, os\nstep=[0]\ndef f():\n    if step[0]==0:\n        step[0]=1; bpy.ops.mesh.primitive_cone_add(); bpy.ops.ed.undo_push(message='x'); return 1\n    if os.path.exists(r'"+flag+"'):\n        bpy.ops.wm.save_mainfile(); return None\n    return 1\nbpy.app.timers.register(f, first_interval=2, persistent=True)")
	user.Env = append(os.Environ(), "BLENDER_USER_RESOURCES="+mine)
	if err := user.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- user.Wait() }()
	v = until("the user's Blender", time.Minute, func(v hub.View) bool { return v.Project.State == "other" && v.Project.File != "" })
	if !v.Project.Loose || !strings.EqualFold(v.Project.File, roof) {
		t.Errorf("%+v", v.Project)
	}
	time.Sleep(6 * time.Second) // it has something to save by now
	if err := h.MoveIn("blender"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Second)
	select {
	case err := <-ended:
		t.Fatal("it closed although work was not saved:", err)
	default:
	}
	if v := view().Project; v.Busy != "move" {
		t.Errorf("%+v", v)
	}
	h.StopMove("blender")
	v = until("staying", 10*time.Second, func(v hub.View) bool { return v.Project.Busy == "" })
	if v.Project.State != "other" || v.Project.Problem == nil {
		t.Errorf("%+v", v.Project)
	}
	os.WriteFile(flag, nil, 0o644)
	time.Sleep(5 * time.Second)
	saved, _ := os.ReadFile(roof)
	if string(saved) == string(first) {
		t.Fatal("the test did not save")
	}
	if err := h.MoveIn("blender"); err != nil {
		t.Fatal(err)
	}
	v = until("moving", 2*time.Minute, func(v hub.View) bool { return v.Project.Busy == "" })
	if v.Project.State != "open" || v.Project.Problem != nil || v.Project.Note == nil || v.Project.Scene != "屋顶.blend" {
		t.Fatalf("%+v", v.Project)
	}
	if b, _ := os.ReadFile(roof); string(b) != string(saved) {
		t.Error("the original was changed")
	}
	until("the plugin", time.Minute, func(v hub.View) bool { return v.State == hub.Running })
	asked.Store(0)
	free("the moved one", run("import bpy\nprint(bpy.data.filepath, 'Cone' in bpy.data.objects)"), "True")
	if l := blender.Opened(); len(l) != 1 || !(cage.System{}).Holds("", l[0].PID) {
		t.Errorf("%+v", l)
	}
	closed()
	if err := h.SetProject("blender", ""); err != nil {
		t.Fatal(err)
	}
	until("the end", 30*time.Second, func(v hub.View) bool { return v.Project.State == "none" })
	fmt.Println("all done")
}
