package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The shortcut opens an app with what it was told to say, also one whose name
// has odd letters in it.
func TestShortcut(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("it opens an app")
	}
	home, _ := os.UserHomeDir()
	dir, err := os.MkdirTemp(home, "axonport test ")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	said := filepath.Join(dir, "said")
	exe := filepath.Join(dir, "It's 一个.app", "Contents", "MacOS", "run")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("#!/bin/sh\necho \"$@\" > \""+said+"\"\n"), 0o755)
	os.WriteFile(filepath.Join(exe, "..", "..", "Info.plist"), []byte(strings.Replace(shortcutInfo, "<string>open</string>", "<string>run</string>", 1)), 0o644)
	to := filepath.Join(dir, "Blender 项目文件夹.app")
	for range 2 { // the second one takes the place of the first
		if err := saveShortcut(to, exe, "--open-project=blender", "/System/Applications/TextEdit.app/Contents/MacOS/TextEdit"); err != nil {
			t.Fatal(err)
		}
	}
	if i, err := os.Stat(filepath.Join(to, "Contents", "Resources", "icon.icns")); err != nil || i.Size() == 0 {
		t.Error("no icon:", err)
	}
	if out, err := exec.Command("open", to).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if b, _ := os.ReadFile(said); strings.TrimSpace(string(b)) == "--open-project=blender" {
			break
		} else if time.Now().After(end) {
			t.Fatalf("it said %q", b)
		}
	}
	os.WriteFile(filepath.Join(dir, "mine.app"), nil, 0o644)
	if saveShortcut(filepath.Join(dir, "mine.app"), exe, "", "") == nil {
		t.Error("a file of the user's was replaced")
	}
}
