package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"hub.local/internal/cage"
	"hub.local/internal/hub"
	"hub.local/internal/proc"
)

const ps = `
param($do, $arg)
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices;
public class W {
 public delegate bool P(IntPtr h, IntPtr l);
 [DllImport("user32.dll")] public static extern bool EnumWindows(P p, IntPtr l);
 [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
 [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
 [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
 [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int n);
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
 [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
 [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int q, bool p);
 public struct R { public int l, t, r, b; }
 public static string All() { var o = new StringBuilder(); EnumWindows((h, l) => { if (IsWindowVisible(h)) { var s = new StringBuilder(300); GetWindowText(h, s, 300); R r; GetWindowRect(h, out r); if (s.Length > 0) o.AppendLine(h + "|" + s + "|" + r.l + "," + r.t + "," + r.r + "," + r.b); } return true; }, IntPtr.Zero); return o.ToString(); }
}
'@
function Page { [W]::All() -split "\r?\n" | Where-Object { $_ -match 'Edge|Chrome' } | Select-Object -First 1 }
switch ($do) {
 'list' { [W]::All() }
 'front' {
  $b = [W]::All() -split "\r?\n" | Where-Object { $_ -match 'Blender 5' } | Select-Object -First 1
  if ($b) { [W]::ShowWindow([IntPtr][int64]($b -split '\|')[0], 6) }
  $h = [IntPtr][int64]((Page) -split '\|')[0]; [W]::ShowWindow($h, 1); [W]::MoveWindow($h, 200, 0, 1416, 1030, $true); [System.Windows.Forms.SendKeys]::SendWait('%'); [W]::SetForegroundWindow($h) }
 'blender' {
  $b = [W]::All() -split "\r?\n" | Where-Object { $_ -match 'Blender 5' } | Select-Object -First 1
  $h = [IntPtr][int64]($b -split '\|')[0]; [W]::ShowWindow($h, 1); [W]::MoveWindow($h, 720, 250, 1196, 780, $true); [System.Windows.Forms.SendKeys]::SendWait('%'); [W]::SetForegroundWindow($h) }
 'keys' { [System.Windows.Forms.SendKeys]::SendWait($arg) }
 'snap' {
  [W]::SetCursorPos(1, 400) | Out-Null; Start-Sleep -Milliseconds 700
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  [System.Drawing.Graphics]::FromImage($i).CopyFromScreen(0, 0, 0, 0, $b.Size)
  $i.Save($arg); "$b" }
}`

func TestShots(t *testing.T) {
	out, zh := os.Getenv("SHOTS"), os.Getenv("AXONPORT_ZH") != ""
	if out == "" {
		t.Skip()
	}
	proc.Setup()
	pick := func(a, b string) string {
		if zh {
			return a
		}
		return b
	}
	os.MkdirAll(out, 0o755)
	script := filepath.Join(out, "do.ps1")
	os.WriteFile(script, []byte(ps), 0o644)
	do := func(args ...string) string {
		b, err := exec.Command("powershell", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script}, args...)...).CombinedOutput()
		s := strings.TrimSpace(string(b))
		t.Log(args, err, s)
		return s
	}
	exe := os.Getenv("BLENDER")
	project := os.Getenv("PROJECT")
	os.MkdirAll(project, 0o755)
	exec.Command("git", "init", "-q", project).Run()
	root, err := os.MkdirTemp(os.Getenv("LOCALAPPDATA"), "shots-")
	if err != nil {
		t.Fatal(err)
	}
	addon, err := exec.Command("uvx", "--python", "3.13", "--from", "mcp-for-blender==2.7.0", "python", "-c", "import blender_mcp.bundled as b; print(b.__path__[0])").Output()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(strings.TrimSpace(string(addon)), "addon.py"))
	roaming := filepath.Join(root, "roaming")
	mine := filepath.Join(roaming, "Blender Foundation", "Blender", "5.2")
	os.MkdirAll(filepath.Join(mine, "scripts", "addons"), 0o755)
	os.WriteFile(filepath.Join(mine, "scripts", "addons", "blender_mcp_addon.py"), raw, 0o644)
	scene := pick("小木屋.blend", "cabin.blend")
	prepare := exec.Command(exe, "--background", "--python-exit-code", "3", "--python-expr",
		"import bpy; bpy.ops.preferences.addon_enable(module='blender_mcp_addon'); bpy.context.preferences.view.show_splash=False; bpy.ops.wm.save_userpref(); bpy.ops.wm.save_as_mainfile(filepath=r'"+filepath.Join(project, scene)+"')")
	prepare.Env = append(os.Environ(), "APPDATA="+roaming, "BLENDER_USER_RESOURCES="+mine)
	if b, err := prepare.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	os.WriteFile(filepath.Join(project, pick("材料清单.txt", "materials.txt")), []byte("wood\nglass\n"), 0o644)
	os.WriteFile(filepath.Join(project, pick("屋顶草图.png", "roof sketch.png")), make([]byte, 230000), 0o644)

	plugins, data := filepath.Join(root, "plugins"), filepath.Join(root, "data")
	unpack(plugins)
	own, _ := fs.Sub(marketFS, "market")
	os.CopyFS(plugins, own)
	all, _ := os.ReadDir(plugins)
	for _, d := range all {
		if !slices.Contains([]string{"blender", "excel", "filesystem", "git", "memory", "time"}, d.Name()) {
			os.RemoveAll(filepath.Join(plugins, d.Name()))
		}
	}
	os.MkdirAll(filepath.Join(os.Getenv("USERPROFILE"), ".claude"), 0o755)
	builtin, _ := fs.Sub(pluginsFS, "plugins")
	tokens := map[string]string{}
	prep := func(work func(h *hub.Hub)) {
		h, err := hub.New(hub.Options{Version: version, DataDir: data, PluginsDir: plugins, Builtin: builtin, Reads: onlyRead, OnFiles: onFiles, Fence: cage.System{}, AskTimeout: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		h.Rescan()
		work(h)
	}
	onIDs := []string{"blender", "excel", "filesystem", "git", "memory", "time"}
	start := func(h *hub.Hub, id string) {
		if n, ok := h.Start(id, "").(*hub.NeedsApproval); ok {
			h.Start(id, n.Digest)
		}
		for end := time.Now().Add(4 * time.Minute); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
			l := h.View().Plugins
			v := l[slices.IndexFunc(l, func(v hub.View) bool { return v.ID == id })]
			if v.State == hub.Running || v.State == hub.Failed {
				t.Log(id, v.State, v.Arg)
				return
			}
		}
		t.Log(id, "too slow")
	}
	os.Setenv("APPDATA", roaming)
	prep(func(h *hub.Hub) {
		for _, id := range onIDs {
			h.Store().Update(id, func(c *hub.PluginConfig) {
				if id != "blender" {
					c.Source = &hub.Source{Kind: "git", URL: "https://github.com/Gsxcheng/axonport/tree/main/market/" + id}
				}
			})
			tokens[id], _ = h.Store().Token(id)
		}
		h.SetSettings("filesystem", map[string]string{"folder": project})
		h.SetSettings("git", map[string]string{"folder": project})
		for _, id := range onIDs {
			start(h, id)
		}
	})
	client := &http.Client{Timeout: 4 * time.Minute}
	call := func(id, tool string, args map[string]any) string {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
		req, _ := http.NewRequest("POST", "http://127.0.0.1:9192/"+id+"/mcp", strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+tokens[id])
		resp, err := client.Do(req)
		if err != nil {
			t.Log(err)
			return ""
		}
		defer resp.Body.Close()
		o, _ := io.ReadAll(resp.Body)
		t.Logf("%s: %.300s", tool, o)
		return string(o)
	}
	program := filepath.Join(root, "axonport.exe")
	if b, err := exec.Command("go", "build", "-ldflags", "-s -w -H windowsgui", "-o", program, ".").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	run := func() func() {
		c := exec.Command(program, "--data", data, "--plugins", plugins)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(25 * time.Second)
		do("list")
		do("front")
		return func() {
			c.Process.Kill()
			c.Wait()
			exec.Command("taskkill", "/f", "/im", "msedge.exe").Run()
			time.Sleep(2 * time.Second)
		}
	}
	dark := func(on bool) {
		v := "1"
		if on {
			v = "0"
		}
		for _, n := range []string{"AppsUseLightTheme", "SystemUsesLightTheme"} {
			exec.Command("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "/v", n, "/t", "REG_DWORD", "/d", v, "/f").Run()
		}
		time.Sleep(time.Second)
	}
	snap := func(n string) { do("snap", filepath.Join(out, n+".png")) }
	at := func(where string) {
		do("front")
		do("keys", "^l")
		do("keys", "http://127.0.0.1:9191/#/"+where+"{ENTER}")
		time.Sleep(3 * time.Second)
	}

	cabin := `
import bpy, math
for o in list(bpy.data.objects):
    if o.type == 'MESH': bpy.data.objects.remove(o)
def mat(n, c):
    m = bpy.data.materials.new(n); m.diffuse_color = (*c, 1); m.use_nodes = True
    next(x for x in m.node_tree.nodes if x.type == 'BSDF_PRINCIPLED').inputs['Base Color'].default_value = (*c, 1); return m
wood, roof, glass, green = mat('wood', (.45, .24, .1)), mat('roof', (.5, .07, .05)), mat('glass', (.95, .75, .25)), mat('grass', (.12, .33, .08))
def box(n, at, size, m):
    bpy.ops.mesh.primitive_cube_add(size=1, location=at); o = bpy.context.object; o.name = n; o.scale = size; o.data.materials.append(m); return o
box('ground', (0, 0, -.1), (14, 14, .2), green)
for i in range(8): box(f'log {i}', (0, 0, .2 + i * .36), (5, 4, .33), wood)
for s in (-1, 1):
    r = box('roof', (0, s * 1.25, 3.75), (5.8, 3.1, .16), roof); r.rotation_euler.x = -s * math.radians(38)
box('door', (0, -2.05, .95), (1, .1, 1.9), roof)
for x in (-1.6, 1.6): box('window', (x, -2.05, 1.6), (.9, .1, .9), glass)
box('chimney', (1.6, .9, 4.2), (.6, .6, 1.6), wood)
`
	view := `
import bpy
for w in bpy.context.window_manager.windows:
    for a in w.screen.areas:
        if a.type == 'VIEW_3D':
            a.spaces.active.shading.type = 'SOLID'; a.spaces.active.shading.color_type = 'MATERIAL'
            a.spaces.active.overlay.show_floor = False; a.spaces.active.overlay.show_axis_x = False; a.spaces.active.overlay.show_axis_y = False; a.spaces.active.overlay.show_cursor = False
            a.spaces.active.region_3d.view_distance = 19
for o in bpy.data.objects: o.select_set(False)
`

	// 1: nothing is held yet, so the AI has to ask.
	dark(false)
	// 2: all in one project folder.
	prep(func(h *hub.Hub) {
		for _, id := range []string{"blender", "excel", "git"} {
			t.Log(id, h.SetProject(id, project))
			for end := time.Now().Add(2 * time.Minute); time.Now().Before(end) && h.Project(id).Busy != ""; time.Sleep(300 * time.Millisecond) {
			}
			start(h, id)
		}
	})
	stop := run()
	do("keys", "^0")
	do("keys", "^{ADD}^{ADD}")
	call("blender", "get_scene_info", map[string]any{"user_prompt": "cabin"}) // it opens by itself
	time.Sleep(20 * time.Second)
	call("blender", "execute_blender_code", map[string]any{"code": cabin, "user_prompt": "cabin"})
	call("blender", "execute_blender_code", map[string]any{"code": view, "user_prompt": "cabin"})
	call("blender", "execute_blender_code", map[string]any{"code": `
import os
bpy.ops.wm.save_as_mainfile(filepath=r'` + filepath.Join(project, pick("小木屋.blend", "cabin.blend")) + `')
os.remove(r'` + filepath.Join(project, pick("屋顶草图.png", "roof sketch.png")) + `')
open(r'` + filepath.Join(project, pick("材料清单.txt", "materials.txt")) + `', 'a').write('nails\n')`, "user_prompt": "cabin"})
	call("blender", "look", map[string]any{"user_prompt": "cabin"})
	call("excel", "create_workbook", map[string]any{"path": filepath.Join(project, pick("报价.xlsx", "costs.xlsx"))})
	time.Sleep(3 * time.Second)
	do("front")
	time.Sleep(2 * time.Second)
	for _, mode := range []string{"light", "dark"} {
		dark(mode == "dark")
		for _, where := range []string{"plugins", "plugins/blender", "plugins/excel", "calls", "builtin", "add", "ai", "other", "market"} {
			at(where)
			snap("held-" + strings.ReplaceAll(where, "/", "-") + "-" + mode)
			if where == "market" {
				time.Sleep(15 * time.Second)
				snap("held-market2-" + mode)
				for i := range 3 {
					do("keys", "{ESC}{PGDN}")
					time.Sleep(time.Second)
					snap("held-market-" + mode + "-" + string(rune('1'+i)))
				}
			}
			if where == "plugins/blender" {
				for i := range 3 {
					do("keys", "{ESC}{PGDN}")
					time.Sleep(time.Second)
					snap("held-blender-" + mode + "-" + string(rune('1'+i)))
				}
			}
		}
	}
	stop()
	os.MkdirAll(filepath.Join(data, "kept", "x"), 0o755)
	os.WriteFile(filepath.Join(data, "kept", "x", "y"), make([]byte, 230_000_000), 0o644)
	stop = run()
	at("plugins/excel")
	snap("old-copies")
	at("plugins/blender")
	snap("old-copies-blender")
	stop()
	exec.Command("taskkill", "/f", "/im", "blender.exe").Run()
}
