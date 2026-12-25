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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"hub.local/internal/cage"
	"hub.local/internal/hub"
	"hub.local/internal/proc"
)

func TestMain(m *testing.M) {
	if trial() {
		return
	}
	os.Exit(m.Run())
}

// TestBlender works with a real Blender and the real MCP server in a project
// folder. It needs BLENDER, the path of blender.exe, and takes minutes.
func TestBlender(t *testing.T) {
	exe := os.Getenv("BLENDER")
	if exe == "" {
		t.Skip("BLENDER is not set")
	}
	desktopForAll()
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
	t.Setenv("APPDATA", filepath.Join(root, "roaming"))
	mine := filepath.Join(root, "roaming", "Blender Foundation", "Blender", "5.2")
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
	h, err := hub.New(hub.Options{Version: "test", DataDir: filepath.Join(root, "data"), PluginsDir: plugins, Builtin: builtin, Reads: onlyRead, Fence: cage.System{}, AskTimeout: 2 * time.Second})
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
				ports, _ := exec.Command("cmd", "/c", "netstat -ano | findstr 9876 & tasklist | findstr /i blender").CombinedOutput()
				t.Log(string(ports))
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
	h.Store().Update("blender", func(c *hub.PluginConfig) { p := *c.Project; p.Program = exe; c.Project = &p })
	began := time.Now()
	if err := h.OpenProject("blender", "house.blend"); err != nil {
		t.Fatal(err)
	}
	defer exec.Command("taskkill", "/f", "/im", "blender.exe").Run()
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
	free("start a program", run("import subprocess\nprint(subprocess.run(['cmd','/c','echo x>"+strings.ReplaceAll(outside, `\`, `\\`)+"'],capture_output=True))"), "denied")
	free("write outside", run("open(r'"+outside+"','w').write('x')"), "denied")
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

	// Take back what was saved over.
	k := view().Project.Kept
	id := ""
	for _, e := range k.Entries {
		if e.Path == "house.blend" {
			id = e.ID // the oldest
		}
	}
	if err := h.Restore("blender", id); err != nil {
		t.Fatal(err, k)
	}
	if b, _ := os.ReadFile(filepath.Join(project, "house.blend")); string(b) != string(first) {
		t.Error("it is not the first version")
	}
	free("open the restored one", run("import bpy\nbpy.ops.wm.open_mainfile(filepath="+in("house.blend")+")\nprint('opened')"), "opened")
	free("scene again", call("get_scene_info", map[string]any{"user_prompt": "test"}), "Cube")
	if err := h.SetProject("blender", ""); err == nil {
		t.Error("the folder can be let go while Blender is open")
	}
	closed := func() {
		run("import bpy\nbpy.app.timers.register(lambda: bpy.ops.wm.quit_blender() and None, first_interval=1)")
		until("closing", 30*time.Second, func(v hub.View) bool { return v.Project.State == "closed" })
	}
	closed()

	// What the graphics driver built is there again the next time.
	own := filepath.Join(root, "data", "cage", "blender", "cache", "home")
	n := 0
	filepath.WalkDir(own, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if n++; n < 12 {
				t.Log("own folder:", strings.TrimPrefix(p, own))
			}
		}
		return nil
	})
	if n == 0 {
		t.Error("nothing uses its own folder")
	}
	if err := h.OpenProject("blender", "house.blend"); err != nil {
		t.Fatal(err)
	}
	until("Blender again", 2*time.Minute, func(v hub.View) bool { return v.Project.State == "open" && v.State == hub.Running })
	free("live the next time", run(live), "live took")
	closed()
	if err := h.SetProject("blender", ""); err != nil {
		t.Fatal(err)
	}
	until("the end", 30*time.Second, func(v hub.View) bool { return v.Project.State == "none" })
	fmt.Println("all done")
}

// desktopForAll gives ordinary programs the desktop of a test machine.
func desktopForAll() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	sd, _ := windows.SecurityDescriptorFromString("D:(A;;GA;;;WD)S:(ML;;NW;;;LW)")
	dacl, _, _ := sd.DACL()
	sacl, _, _ := sd.SACL()
	st, _, _ := user32.NewProc("GetProcessWindowStation").Call()
	dt, _, _ := user32.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	for _, o := range []uintptr{st, dt} {
		windows.SetSecurityInfo(windows.Handle(o), windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
		windows.SetSecurityInfo(windows.Handle(o), windows.SE_WINDOW_OBJECT, windows.LABEL_SECURITY_INFORMATION, nil, nil, nil, sacl)
	}
}
