package bin

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func list(dir string) (out []string) {
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			r, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	slices.Sort(out)
	return
}

func program(t *testing.T, names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil && exec.Command(p, "--version").Run() == nil {
			return p
		}
	}
	if os.Getenv("CI") != "" {
		t.Fatal("none of these is here: ", names)
	}
	t.Skip("none of these is here: ", names)
	return ""
}

// place makes a project with some files, and a folder outside it.
func place(t *testing.T) (project, out string) {
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project, out = filepath.Join(top, "我的 project"), filepath.Join(top, "out")
	for _, f := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt", "keep.txt", "sub/a.txt", "sub/deep/x.png", "tree/1", "tree/in/2", "tree2/1", ".git/index", ".git/index.lock"} {
		p := filepath.Join(project, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(f), 0o644)
	}
	os.MkdirAll(filepath.Join(project, "empty", "in"), 0o755)
	os.MkdirAll(out, 0o755)
	os.WriteFile(filepath.Join(out, "o.txt"), nil, 0o644)
	return
}

func do(t *testing.T, dir string, out string, args ...string) {
	t.Helper()
	c := exec.Command(args[0], args[1:]...)
	c.Dir, c.Env = dir, append(os.Environ(), "OUT="+out, "PYTHONIOENCODING=utf-8")
	b, err := c.CombinedOutput()
	if err != nil || strings.Contains(string(b), "WRONG") {
		t.Fatalf("%v\n%s", err, b)
	}
	t.Logf("%s", b)
}

// after is what has to be in the project when either script is done.
var after = []string{
	".git/index",
	"keep.txt", "moved.txt", "new.txt",
	"待删除/a (2).txt", "待删除/a.txt", "待删除/b.txt", "待删除/c.txt", "待删除/sub/deep/x.png", "待删除/tree/1", "待删除/tree/in/2", "待删除/tree2/1",
}

func check(t *testing.T, project, out string) {
	t.Helper()
	if l := list(project); !slices.Equal(l, slices.Sorted(slices.Values(after))) {
		t.Errorf("%q", l)
	}
	if l := list(out); len(l) != 0 {
		t.Errorf("outside: %q", l)
	}
	if _, err := os.Stat(filepath.Join(project, "empty")); err == nil {
		t.Error("an empty folder stays")
	}
	if n, size := Look(filepath.Join(project, Chinese)); n != 8 || size == 0 {
		t.Error(n, size)
	}
	if In(project, English) != Chinese || In(out, English) != English || In(out, "") != English {
		t.Error("the name of the folder")
	}
}

func TestPython(t *testing.T) {
	py := program(t, "python3", "python")
	project, out := place(t)
	script := filepath.Join(t.TempDir(), "x.py")
	os.WriteFile(script, []byte("import os as _early\nfrom os import unlink as held\nimport "+by("nt", "posix")+" as raw\n"+Python(project, Chinese, true)+`
import glob, io, contextlib, os, pathlib, shutil, subprocess, sys, tempfile
P, OUT = os.getcwd(), os.environ["OUT"]
def no(what, f, *a, **k):
    try:
        f(*a, **k)
    except PermissionError as e:
        assert "待删除" in str(e), e
    else:
        print("WRONG, went through:", what)
said = io.StringIO()
with contextlib.redirect_stdout(said):
    os.remove("a.txt")
assert "moved to" in said.getvalue()
assert not os.path.exists("a.txt")
os.unlink(os.path.join(P, "b.txt"))
pathlib.Path("c.txt").unlink()
os.replace("sub/a.txt", "a.txt"); os.remove(b"a.txt")   # a second one of that name
shutil.rmtree("tree")
shutil.rmtree(os.path.join(P, "sub"), ignore_errors=True)
shutil.rmtree(pathlib.Path("tree2"))
shutil.rmtree("empty")
os.remove(".git/index.lock")
try: os.remove("nothing"); print("WRONG")
except FileNotFoundError: pass
pathlib.Path("nothing").unlink(missing_ok=True)
# Saving the way that Blender and many others do is no deleting.
open("new.txt", "w").write("1"); open("new.txt@", "w").write("2"); os.replace("new.txt@", "new.txt")
os.rename("d.txt", "moved.txt"); shutil.move("e.txt", "moved.txt")
no("the folder itself", shutil.rmtree, P)
no("in the folder", os.remove, "待删除/a.txt")
no("the folder for it", shutil.rmtree, "待删除")
no("renaming it", os.rename, "待删除", "x")
no("moving out", os.rename, "keep.txt", os.path.join(OUT, "k.txt"))
no("one held from before", held, "keep.txt")
no("the system's own", raw.unlink, "keep.txt")
no("a command", subprocess.run, ["rm", "keep.txt"])
no("a command in a shell", subprocess.run, "cd . && del keep.txt", shell=True)
no("os.system", os.system, "rm -f keep.txt")
subprocess.run([sys.executable, "-c", "x = 1\ndel x"], check=True)
subprocess.run([sys.executable, "-c", "print('rm keep.txt')"], check=True)
# Elsewhere all is as always.
os.remove(os.path.join(OUT, "o.txt"))
with tempfile.TemporaryDirectory(dir=OUT) as d:
    open(os.path.join(d, "x"), "w").write("1")
with tempfile.NamedTemporaryFile(dir=OUT): pass
`), 0o644)
	do(t, project, out, py, script)
	check(t, project, out)
}

func TestNode(t *testing.T) {
	node := program(t, "node")
	project, out := place(t)
	guard := filepath.Join(t.TempDir(), "guard.js")
	os.WriteFile(guard, []byte(Node(project, Chinese)), 0o644)
	script := filepath.Join(t.TempDir(), "x.mjs")
	os.WriteFile(script, []byte(`
import fs, { unlinkSync } from "node:fs";
import { rm, unlink } from "node:fs/promises";
import path from "node:path";
import cp from "node:child_process";
import { pathToFileURL } from "node:url";
const P = process.cwd(), OUT = process.env.OUT, wrong = (...a) => console.log("WRONG", ...a);
const no = async (what, f) => { try { await f(); wrong("went through:", what); } catch (e) { if (!e.message.includes("待删除")) wrong(what, e); } };
const later = f => new Promise((yes, not) => f(e => e ? not(e) : yes()));
fs.unlinkSync("a.txt");
await unlink(path.join(P, "b.txt"));
await later(done => fs.unlink(pathToFileURL(path.join(P, "c.txt")), done));
fs.renameSync("sub/a.txt", "a.txt"); unlinkSync(Buffer.from("a.txt"));
fs.rmSync("tree", { recursive: true, force: true });
await rm("sub", { recursive: true });
await later(done => fs.rm("tree2", { recursive: true }, done));
fs.rmSync("empty", { recursive: true });
fs.unlinkSync(".git/index.lock");
fs.rmSync("nothing", { force: true });
try { fs.unlinkSync("nothing"); wrong("nothing"); } catch (e) { if (e.code !== "ENOENT") wrong(e); }
fs.writeFileSync("new.txt", "1"); fs.writeFileSync("new.txt@", "2"); fs.renameSync("new.txt@", "new.txt");
fs.renameSync("d.txt", "moved.txt"); await fs.promises.rename("e.txt", "moved.txt");
await no("the folder itself", () => fs.rmSync(P, { recursive: true }));
await no("in the folder", () => rm("待删除/a.txt"));
await no("the folder for it", () => fs.rmSync("待删除", { recursive: true }));
await no("renaming it", () => fs.renameSync("待删除", "x"));
await no("moving out", () => later(done => fs.rename("keep.txt", path.join(OUT, "k.txt"), done)));
await no("a command", () => cp.spawnSync("rm", ["keep.txt"]));
await no("a command later", () => cp.spawn("rm", ["keep.txt"]));
await no("a line", () => cp.execSync("cd . && del keep.txt"));
await no("a line later", () => cp.exec("cd . && rm keep.txt"));
cp.execFileSync(process.execPath, ["-e", "let x = {a: 1}\ndelete x.a"]);
fs.unlinkSync(path.join(OUT, "o.txt"));
const d = fs.mkdtempSync(path.join(OUT, "t-")); fs.writeFileSync(path.join(d, "x"), "1"); fs.rmSync(d, { recursive: true });
`), 0o644)
	do(t, project, out, node, "--require", guard, script)
	check(t, project, out)
}

func by(windows, other string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return other
}

func TestCommands(t *testing.T) {
	// Go has no look-ahead, which only stands at the ends here.
	re := func(s string) *regexp.Regexp {
		return regexp.MustCompile("(?i)" + strings.ReplaceAll(s, `(?=\s|$)`, `(?:\s|$)`))
	}
	del, own := re(deleting), re(guarded)
	for cmd, want := range map[string]bool{
		"rm a": true, "/bin/rm -rf a": true, "sudo rm a": true, `"C:\Program Files\Git\usr\bin\rm.exe" a`: true, "cmd /c del a.txt": true, "cmd /c rd /s /q a": true, `bash -c "rm a"`: true,
		"powershell -Command Remove-Item a": true, "ls; rm a": true, "find . -name x -delete": true, "find . -exec rm {} +": true, "git clean -fdx": true, "git -C x rm a": true, "[System.IO.File]::Delete('a')": true, "robocopy a b /mir": true, "rsync -a --delete a b": true,
		"echo rm": false, "format": false, `git commit -m "rm old files"`: false, "git commit -m clean up": false, "ffmpeg -i rm.mp4 o.mp4": false, "mv a b": false, "ren a b": false, "npm run clean": false, "python -c \"x=1\ndel x\"": false, `C:\Python\python.exe -c "del x"`: false, "robocopy a b": false, "harm x": false, "cargo clean": false,
	} {
		if got := !own.MatchString(cmd) && del.MatchString(cmd); got != want {
			t.Errorf("%q: %v", cmd, got)
		}
	}
}
