package review

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		`D:\Work\A.png`: "d:/work/a.png", `D:/work/./x//y.png`: "d:/work/x/y.png", `D:\`: "d:",
		`D:work\a`: "", `\\host\s\a`: "", `//host/s/a`: "", `\\?\D:\a`: "", `D:/a/../b`: "", `D:/a.txt:x`: "", `D:/a. `: "", `D:/a./b`: "",
		`D:/nul`: "", `D:/con.txt`: "", `D:/PROGRA~1/x`: "", `D:/a*`: "", "": "", "a.png": "", "/a": "", "D:/a\n": "",
	} {
		if got := clean(in, true); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"/w/A.png": "/w/A.png", "/w/../x": "", "//x/y": "", "x": "", "": ""} {
		if got := clean(in, false); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestPlaces(t *testing.T) {
	home, _ := os.UserHomeDir()
	d := Disk{Windows: true, Avoid: []string{`E:\axon\data`}, Program: `F:\Downloads\axonport\axonport.exe`}
	for p, want := range map[string]string{
		`D:\work\a.png`: `D:\work`, `D:/Work/tex/a.png`: `D:\Work\tex`, `D:\a.png`: "", `C:\Windows\a`: "", `C:\Windows\Temp\a`: "", `C:\Program Files\x\a`: "",
		`E:\axon\data\a`: "", `E:\axon\data\logs\a`: "", `E:\axon\a`: "", `E:\axon2\a`: `E:\axon2`,
		`F:\Downloads\a`: "", `F:\Downloads\axonport\a`: "", `F:\Downloads\work\a`: `F:\Downloads\work`, `F:\Downloads\axonport\work\a`: `F:\Downloads\axonport\work`,
		`F:\Downloads\.ssh\a`: "", `a.png`: "", `//x/y/a`: "", `D:/x/../a`: "",
	} {
		if got := d.Dir(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{home + "/a", "/a", "/etc/cron.d/a", "/usr/a/b", home + "/Library/LaunchAgents/a", strings.ToUpper(home) + "/library/a/b", home + "/.ssh/a", home + "/x/.git/hooks/a"} {
			if got := (Disk{}).Dir(p); got != "" {
				t.Errorf("%s: %q", p, got)
			}
		}
	}
}

func TestLook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test folder is in AppData, where nothing may be allowed")
	}
	base, _ := filepath.EvalSymlinks(t.TempDir()) // on a Mac it lies behind a link
	root := filepath.Join(base, "work")
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	os.MkdirAll(filepath.Join(base, "work2"), 0o755)
	for _, n := range []string{"old.blend", "mine.blend", "cam1.png", "own1.png"} {
		os.WriteFile(filepath.Join(root, n), nil, 0o644)
	}
	d := Disk{Made: func(k string) bool { return filepath.Base(k) == "mine.blend" || filepath.Base(k) == "own1.png" }}
	for name, want := range map[string]State{
		"new.blend": Free, "sub/deep/new.png": Free, "mine.blend": Free, "old.blend": Taken, "sub": Free, "x.exe": Runs, "x.BAT": Runs, "x.lnk": Runs, "../work2/x": Strange,
	} {
		if got := d.Look(root+"/"+name, root+"/"+name, "", false, false); got.State != want {
			t.Errorf("%s: %+v, want %d", name, got, want)
		}
	}
	for begin, want := range map[string]State{"cam": Taken, "cam2": Free, "own": Free, "shot_": Free, "": Taken} {
		if got := d.Look(root+"/"+begin, root+"/"+begin+"0.png", ".png", true, false); got.State != want {
			t.Errorf("%s…: %+v, want %d", begin, got, want)
		}
	}
	os.Symlink(filepath.Join(base, "work2"), filepath.Join(root, "link"))
	if got := d.Look(root+"/link/x.png", root+"/link/x.png", "", false, false); got.State != Strange {
		t.Errorf("through a link: %+v", got)
	}
}
