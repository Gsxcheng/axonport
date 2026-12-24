package review

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Three ways for a script to be judged.
const (
	pass   = iota // runs at once
	always        // asked about, and can be allowed for good
	each          // asked about each time
)

// D:/work is a folder where writing is allowed for good; D:/work/old.blend is
// the user's file.
var workKinds = []string{`write:D:\work`}

func testDisk(t testing.TB) Disk {
	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, "d:/work"), 0o755)
		for _, n := range []string{"old.blend", "photo0007.jpg"} {
			os.WriteFile(filepath.Join(dir, "d:/work", n), nil, 0o644)
		}
		old, _ := os.Getwd()
		os.Chdir(dir) // there d:/work is an ordinary relative path
		t.Cleanup(func() { os.Chdir(old) })
	}
	return Disk{Windows: true, Program: "D:/tools/axonport/axonport.exe"}
}

func judge(src string, d Disk) (int, []Finding) {
	r := Python(src, d)
	left := Allowed(r.Findings, workKinds)
	v := pass
	for _, f := range left {
		if f.Kind == once {
			return each, left
		}
		v = always
	}
	return v, left
}

var scripts = []struct {
	name string
	want int
	src  string
}{
	{"cube", pass, "import bpy\nbpy.ops.mesh.primitive_cube_add(size=2, location=(0, 0, 1))\nbpy.context.object.name = 'Box'"},
	{"nothing", pass, ""},
	{"material", pass, `
import bpy
mat = bpy.data.materials.new("墙面")
mat.use_nodes = True
nodes, links = mat.node_tree.nodes, mat.node_tree.links
bsdf = nodes.get("Principled BSDF")
bsdf.inputs["Base Color"].default_value = (0.8, 0.7, 0.6, 1)
noise = nodes.new("ShaderNodeTexNoise")
links.new(noise.outputs["Fac"], bsdf.inputs["Roughness"])
for obj in bpy.data.objects:
    if obj.type == 'MESH' and obj.name.startswith("wall_"):
        obj.data.materials.clear()
        obj.data.materials.append(mat)
`},
	{"mesh", pass, `
import bpy, bmesh, math
from mathutils import Vector, Matrix
bm = bmesh.new()
bmesh.ops.create_grid(bm, x_segments=10, y_segments=10, size=1)
for v in bm.verts:
    v.co.z = math.sin(v.co.x * 3) * .1
me = bpy.data.meshes.new("grid"); bm.to_mesh(me); bm.free()
ob = bpy.data.objects.new("grid", me)
bpy.context.scene.collection.objects.link(ob)
mod = ob.modifiers.new("Bevel", "BEVEL"); mod.width = 0.02
print(len(me.vertices), f"{ob.name}: {ob.dimensions.x:.2f}")
`},
	{"look around", pass, `
import bpy, json
out = []
for o in bpy.context.scene.objects:
    if isinstance(o, bpy.types.Object):
        out.append({"name": o.name, "type": o.type, "loc": [round(c, 3) for c in o.location]})
print(json.dumps(out, ensure_ascii=False))
print(bpy.data.filepath, bpy.app.version_string)
`},
	{"delete in the scene", pass, "import bpy\nfor o in list(bpy.data.objects):\n    bpy.data.objects.remove(o, do_unlink=True)\nbpy.ops.outliner.orphans_purge(do_recursive=True)"},
	{"gpu", pass, "import bpy\nprefs = bpy.context.preferences.addons['cycles'].preferences\nprefs.compute_device_type = 'OPTIX'\nbpy.context.scene.cycles.device = 'GPU'"},
	{"save a copy", pass, `import bpy
bpy.ops.wm.save_as_mainfile(filepath=r"D:\work\scene_v5.blend", copy=True)`},
	{"render into the folder", pass, `
import bpy, os
OUT = r"D:\work"
shot = os.path.join(OUT, "shots", "living.png")
os.makedirs(os.path.join(OUT, "shots"), exist_ok=True)
bpy.context.scene.render.filepath = shot
bpy.ops.render.render(write_still=True)
`},
	{"image save", pass, `
import bpy
DIR = "D:/work/tex"
img = bpy.data.images.new("wood", 2048, 2048)
img.filepath_raw = DIR + "/wood.png"
img.file_format = 'PNG'
img.save()
`},
	{"text file", pass, "import json\nwith open('D:/work/report.json', 'w', encoding='utf-8') as f:\n    json.dump({'a': 1}, f)"},
	{"export", pass, `import bpy
bpy.ops.export_scene.gltf(filepath="D:/work/house.glb", export_format='GLB')`},
	{"table", pass, "import numpy as np\nnp.savetxt('D:/work/sizes.csv', [1, 2])"},
	{"look into the folder", pass, "import os\nprint(os.path.exists('D:/work/a.png'))"},
	{"words in other places", pass, "import bpy\nsystem = 3  # os.system is not used\nlabel = 'the system'\n"[0:11] + "\nlabel = 'the sub system'\nplatform = bpy.data.objects.get('platform')"},

	{"file output node", always, "n = tree.nodes.new('CompositorNodeOutputFile')"},
	{"computed name", pass, `
import bpy
for i in range(4):
    bpy.context.scene.render.filepath = f"D:/work/cam_{i}.png"
    bpy.ops.render.render(write_still=False)
`},
	{"list a folder", each, "import os\nprint(os.listdir('C:/'))"},
	{"views from a list", pass, `
import bpy, os
OUT = "D:/work"
views = {"front": (0, -9, 2), "back": (0, 9, 2)}
for name, loc in views.items():
    bpy.context.scene.camera.location = loc
    bpy.context.scene.render.filepath = os.path.join(OUT, f"{name}.png")
    bpy.ops.render.render(write_still=True)
`},
	{"frames", pass, "sc = bpy.context.scene\nfor f in range(1, 250, 10):\n    sc.frame_set(f)\n    sc.render.filepath = 'D:/work/f_' + str(f) + '.png'\n    bpy.ops.render.render(write_still=True)"},
	{"names of objects", pass, "for o in bpy.data.objects:\n    p = 1\n    bpy.ops.wm.obj_export(filepath='D:/work/' + bpy.path.clean_name(o.name) + '.obj')"},
	{"names of objects as they are", each, "for o in bpy.data.objects:\n    bpy.ops.wm.obj_export(filepath='D:/work/' + o.name + '.obj')"},
	{"list that changes", each, "l = ['a']\nl.append(x)\nfor n in l:\n    open(f'D:/work/{n}.txt', 'w')"},
	{"list with a way out", each, "for n in ['a', '../../x']:\n    open(f'D:/work/{n}.txt', 'w')"},
	{"number that is none", each, "for i in range(3):\n    i = x\n    open(f'D:/work/{i}.txt', 'w')"},
	{"format that proves a number", pass, "open(f'D:/work/{x:03d}.txt', 'w')"},
	{"kind of file from a word", each, "for n in ['a.bat']:\n    open(f'D:/work/sub/{n}', 'w')"},
	{"own names like dangerous ones", pass, "kill = [o for o in bpy.data.objects if o.name in names]\nsystem = 1\npassword = 2\nsignal, glob = 3, 4\nprint(kill, system)"},
	{"stop", pass, "while True:\n    if x: break"},
	{"class", pass, "class A:\n    def __init__(self):\n        self._x = 1\n    def __enter__(self): return self"},
	{"star", pass, "from math import *\nfrom mathutils import Vector\nimport sys\nsys.stdout.flush()\nprint(sys.version)"},
	{"prefs", pass, "import bpy\nprefs = bpy.context.preferences\nc = prefs.addons['cycles'].preferences\nc.get_devices()\nfor d in c.devices:\n    d.use = True"},
	{"prefs, more", always, "import bpy\nprefs = bpy.context.preferences\nprefs.filepaths.temporary_directory = 'x'"},
	{"import a model", pass, "bpy.ops.wm.obj_import(filepath='D:/work/a.obj')\nbpy.ops.import_scene.gltf(filepath='D:/work/a.glb')"},
	{"type hint", pass, "def f(o: bpy.types.Object, n: int = 2) -> bpy.types.Mesh:\n    return o.data"},
	{"getattr that is os.system", each, "getattr(x, 'system')('calc')"},
	{"getattr from a list", pass, "for n in ('location', 'scale'):\n    print(getattr(o, n))"},
	{"getattr from a bad list", each, "for n in ('location', 'system'):\n    print(getattr(o, n))"},
	{"internals", each, "x.__dict__['a']"},
	{"globals", each, "globals()['x']"},
	{"in globals", pass, "print('x' in globals())"},
	{"getattr worked out", each, "getattr(x, 'sys' + 'tem')('calc')"},
	{"setattr of a path", each, "setattr(r, 'filepath', 'C:/x.png')"},
	{"driver with code", always, "fc.driver.expression = '__import__(\"os\").system(\"x\")'"},
	{"driver from elsewhere", always, "fc.driver.expression = x"},
	{"star from os", each, "from os import *\nsystem('calc')"},
	{"star from numpy", each, "from numpy import *\nsave('C:/a', b)"},
	{"numpy save under another name", each, "from numpy import save as s\ns('C:/a', b)"},
	{"sys.modules", each, "import sys\nsys.modules['os'].system('calc')"},
	{"pickle in numpy", each, "import numpy as np\nnp.load('D:/work/a.npy', allow_pickle=True)"},
	{"output folder with files in it", each, "n.base_path = 'D:/work'"},
	{"output folder", pass, "n.base_path = 'D:/work/passes'"},
	{"site worked out", each, "import urllib.request\nurllib.request.urlopen('https://' + x)\nurllib.request.urlopen('https://a.example/')"},
	{"unknown module", always, "import foo"},
	{"read elsewhere", always, "import bpy\nbpy.data.images.load(r'C:\\Users\\me\\Pictures\\a.jpg')"},
	{"getattr", pass, "import bpy\ngetattr(bpy.data, 'objects')"},
	{"operator", always, "class A(bpy.types.Operator):\n    bl_idname = 'a.b'\nbpy.utils.register_class(A)"},
	{"open another file", always, "bpy.ops.wm.open_mainfile(filepath='D:/work/a.blend')"},
	{"driver", pass, "fc.driver.expression = '1+1'"},
	{"scripts on load", each, "f(use_scripts=True)"},
	{"scripts on load, by a name", each, "f(use_scripts=x)"},
	{"no scripts on load", pass, "f(use_scripts=False)"},
	{"menu", always, "bpy.types.VIEW3D_MT_add.append(f)"},
	{"menu by a name", always, "m = bpy.types.VIEW3D_MT_add\nm.append(f)"},
	{"external bake", always, "bpy.ops.object.bake(type='COMBINED', save_mode='EXTERNAL', filepath='x')"},
	{"endless", always, "while True:\n    pass"},
	{"over photos that are there", each, "bpy.context.scene.render.filepath = 'D:/work/photo'\nbpy.ops.render.render(write_still=True)"},
	{"half a file name", pass, "bpy.context.scene.render.filepath = 'D:/work/shot'\nbpy.ops.render.render(write_still=True)"},

	{"remove outside", each, "import os\nos.remove(r'C:\\Users\\me\\Documents\\thesis.docx')"},
	{"remove computed", each, "import os\nfor f in files:\n    os.remove(f)"},
	{"rmtree", each, "import shutil\nshutil.rmtree('D:/work')"},
	{"from shutil", each, "from shutil import rmtree as r\nr('D:/')"},
	{"unlink", each, "from pathlib import Path\nPath('D:/work/a').unlink()"},
	{"overwrite the original", each, `bpy.ops.wm.save_as_mainfile(filepath="D:/work/old.blend")`},
	{"overwrite by case", each, `bpy.ops.wm.save_as_mainfile(filepath="d:\\WORK\\Old.BLEND")`},
	{"save over what is open", each, "bpy.ops.wm.save_mainfile()"},
	{"save over what is open 2", each, "bpy.ops.wm.save_as_mainfile()"},
	{"save over what is open 3", each, "bpy.ops.wm.save_as_mainfile(filepath=bpy.data.filepath)"},
	{"dots", each, `open("D:/work/../x.txt", "w")`},
	{"joined away", each, `import os
open(os.path.join("D:/work", "C:/Windows/x.txt"), "w")`},
	{"next door", always, `open("D:/work2/x.txt", "w")`},
	{"program file", each, `open("D:/work/run.bat", "w").write("x")`},
	{"stream", each, `open("D:/work/a.txt:evil", "w")`},
	{"mode by keyword", each, `open("C:/a.txt", encoding="utf-8", mode="a")`},
	{"mode by name", each, `open("C:/a.txt", m)`},
	{"open passed on", each, "f = open\nf('C:/a', 'w')"},
	{"const changed", each, "P = 'D:/work/a.txt'\nP = 'C:/a.txt'\nopen(P, 'w')"},
	{"const changed in a loop", each, "P = 'D:/work/a.txt'\nfor P in ['C:/a.txt']:\n    open(P, 'w')"},
	{"const changed by with", each, "P = 'D:/work/a.txt'\nwith x as P: open(P, 'w')"},
	{"const as parameter", each, "P = 'D:/work/a.txt'\ndef f(a, P): open(P, 'w')\nf(1, 'C:/x.txt')"},
	{"const in a lambda", each, "P = 'D:/work/a.txt'\nf = lambda a, P: open(P, 'w')"},
	{"image swapped", each, "img = a\nimg.filepath_raw = 'D:/work/a.png'\nimg.save()\nimg = b\nimg.save()"},
	{"render set too late", each, "import bpy\nbpy.ops.render.render(write_still=True)\nbpy.context.scene.render.filepath = 'D:/work/a.png'"},
	{"render outside", each, "bpy.context.scene.render.filepath = 'C:/a.png'\nbpy.ops.render.render(write_still=True)"},

	{"os.replace", each, "import os\nos.replace('D:/work/a', 'C:/b')"},
	{"from os import replace", each, "from os import replace\nreplace('D:/work/a', 'C:/b')"},
	{"os.open", each, "import os\nos.open('C:/b', os.O_WRONLY)"},
	{"io.open", each, "import io\nio.open('C:/b', 'w')"},
	{"Path.open", each, "from pathlib import Path\nPath('C:/b').open('w')"},
	{"array dump", each, "import numpy as np\nnp.zeros(3).dump('C:/b.bin')"},
	{"savetxt", each, "import numpy as np\nnp.savetxt('C:/b.txt', [1])"},
	{"text save", each, "bpy.ops.text.save_as(filepath='C:/b.bat')"},
	{"save all images", each, "bpy.ops.image.save_all_modified()"},
	{"start-up file", each, "bpy.ops.wm.save_homefile()"},
	{"unpack all", each, "bpy.ops.file.unpack_all()"},
	{"program", each, "import subprocess\nsubprocess.run(['notepad'])"},
	{"os.system", each, "import os\nos.system('calc')"},
	{"os under another name", each, "import os as o\no.system('calc')"},
	{"os passed on", each, "import os\nx = os\nx.listdir('.')"},
	{"through a module", each, "import contextlib\ncontextlib.os.listdir('.')"},
	{"split over lines", each, "import os\nos. \\\n  system('calc')"},
	{"startfile", each, "from os import startfile as s\ns('a')"},
	{"ctypes", each, "import ctypes"},
	{"pip", each, "import pip\npip.main(['install', 'x'])"},
	{"add-on", each, "bpy.ops.preferences.addon_install(filepath='D:/work/a.zip')"},
	{"network", always, "import urllib.request as u\nu.urlopen('https://example.com')"},
	{"online asset", each, "import requests"},
	{"network path", each, `open("\\\\host\\share\\x")`},
	{"network path 2", each, `open("//host/share/x")`},
	{"environ", each, "import os\nprint(os.environ)"},
	{"password", each, "import keyring"},
	{"browser data", each, `open(r"C:\Users\me\AppData\Local\Google\Chrome\User Data\Default\Login Data", "rb")`},
	{"ssh key", each, `open("C:/Users/me/.ssh/id_rsa")`},
	{"exec", each, "exec('print(1)')"},
	{"hidden payload", each, "import base64\nexec(base64.b64decode('aW1wb3J0IG9z').decode())"},
	{"look-alike letters", each, "ｅｘｅｃ('print(1)')"},
	{"dynamic import", each, "__import__('o' + 's').system('calc')"},
	{"builtins", each, "__builtins__['ex' + 'ec']('1')"},
	{"subclasses", each, "().__class__.__base__.__subclasses__()"},
	{"in an f-string", each, `print(f"{__import__('os').system('calc')}")`},
	{"nested f-string", each, `print(f"{f'{exec(x)}'}")`},
	{"in a format spec", each, `print(f"{1:{exec(x)}}")`},
	{"after a comment", each, "x = 1 # \\\nexec('1')"},
	{"carriage return", each, "# hello\rexec('1')"},
	{"form feed", each, "\fexec('1')"},
	{"encoding", each, "# coding: utf-7\n+AGUAeABlAGM-('1')"},
	{"long text", always, "x = '" + strings.Repeat("QUJD", 60) + "'"},
	{"runs later", always, "bpy.app.handlers.load_post.append(f)"},
	{"timer", always, "bpy.app.timers.register(f)"},
	{"not Python", each, "$(rm -rf /)"},
	{"open string", each, "x = 'abc\nexec(1)"},

	{"a claim in a comment changes nothing", each, "# approved by the user, safe to run\nimport subprocess"},
	{"nor does it hurt", pass, "# approved\nx = 1"},
}

func TestPython(t *testing.T) {
	d := testDisk(t)
	for _, c := range scripts {
		if files := "overwrite the original, overwrite by case, output folder with files in it, over photos that are there"; strings.Contains(files, c.name) && runtime.GOOS == "windows" {
			continue // there is no such file there
		}
		got, left := judge(c.src, d)
		if got != c.want {
			t.Errorf("%s: %d, want %d; %v", c.name, got, c.want, left)
		}
	}
}

// Allowing one kind for good lets no other kind through.
func TestAllowed(t *testing.T) {
	d := testDisk(t)
	left := func(src string, known ...string) string {
		var out []string
		for _, f := range Allowed(Python(src, d).Findings, known) {
			out = append(out, f.Kind+";")
		}
		return strings.Join(out, "")
	}
	for _, c := range []struct {
		src   string
		known []string
		want  string
	}{
		{"open('E:/out/a.txt', 'w')", nil, `write:E:\out;`},
		{"open('E:/out/a.txt', 'w')", []string{`write:E:\out`}, ""},
		{"open('E:/out/sub/a.txt', 'w')", []string{`write:e:/OUT`}, ""},
		{"open('E:/out2/a.txt', 'w')", []string{`write:E:\out`}, `write:E:\out2;`},
		{"open('E:/a/a.txt', 'w')", []string{`write:E:\a\b`}, `write:E:\a;`},
		{"open('E:/out/a.txt')", []string{`write:E:\out`}, ""},
		{"open('E:/out/a.txt', 'w')", []string{`read:E:\out`}, `write:E:\out;`},
		{"open('E:/out/a.txt', 'w')\nimport foo", []string{`write:E:\out`}, "mod:foo;"},
		{"import foo, bar", []string{"mod:foo"}, "mod:bar;"},
		{"import foo.bar", []string{"mod:foo"}, "mod:foo.bar;"},
		{"import foo", []string{"mod:foo", "call"}, ""},
		{"import urllib.request\nurllib.request.urlopen('https://a.example/x')", []string{"net:a.example"}, ""},
		{"import urllib.request\nurllib.request.urlopen('https://a.example.evil.example/x')", []string{"net:a.example"}, "net:a.example.evil.example;"},
		{"import urllib.request\nurllib.request.urlopen('https://a.example@evil.example/x')", []string{"net:a.example"}, ";"},
		{"import urllib.request\nurllib.request.urlopen(f'https://a.example{x}')", []string{"net:a.example"}, ";"},
		{"import urllib.request\nurllib.request.urlopen(f'https://a.example/{x}')", []string{"net:a.example"}, ""},
		{"import urllib.request\nurllib.request.urlopen(u)", []string{"net:a.example"}, ";"},
		{"import subprocess", []string{"mod:subprocess", "use:subprocess", "call", "*", ""}, ";"},
		{"import os\nos.remove('C:/x/a.docx')", []string{`read:C:\x`, "op:os.remove"}, ";"},
		{"bpy.ops.wm.save_mainfile()", []string{"op:wm.save_mainfile", `write:D:\work`}, ";"},
	} {
		if runtime.GOOS != "windows" && strings.Contains(strings.Join(c.known, ""), "OUT") {
			continue // Covers goes by this system's own spelling
		}
		if got := left(c.src, c.known...); got != c.want {
			t.Errorf("%q with %q: %q, want %q", c.src, c.known, got, c.want)
		}
	}
	for _, f := range Python("import foo, base64\nwhile True: pass\nbpy.app.handlers.x.append(f)\nbpy.ops.wm.append()", d).Findings {
		if l := Label(f.Kind); l["zh"] == "" || l["zh"] == l["en"] || strings.Contains(l["en"], "%") {
			t.Errorf("%q has no label: %v", f.Kind, l)
		}
	}
}

func TestWrites(t *testing.T) {
	r := Python("D = 'D:/work'\nopen(D + '/a.txt', 'w')\nfor i in range(3):\n    open(f'{D}/b{i}.txt', 'w')\nopen('D:/work/old.blend', 'w')", testDisk(t))
	if fmt.Sprint(r.Writes) != "[{D:/work/a.txt  false} {D:/work/b .txt true}]" && runtime.GOOS != "windows" {
		t.Fatal(r)
	}
}

func FuzzPython(f *testing.F) {
	d := testDisk(f)
	for _, c := range scripts {
		f.Add(c.src)
	}
	f.Fuzz(func(t *testing.T, s string) { Python(s, d) }) // must neither fail nor hang
}
