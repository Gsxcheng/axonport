package cage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	Step()
	os.Exit(m.Run())
}

func TestLandlock(t *testing.T) {
	if err := Usable(); err != nil {
		t.Skip(err)
	}
	base := t.TempDir() // under /tmp, which is shut
	folder := filepath.Join(base, "work")
	os.MkdirAll(folder, 0o755)
	secret := filepath.Join(base, "secret.txt")
	os.WriteFile(secret, []byte("x"), 0o600)
	home, _ := os.UserHomeDir()
	id := New()
	if _, err := id.Open(folder); err != nil {
		t.Fatal(err)
	}
	script := strings.Join([]string{
		"echo in > in.txt && echo wrote-in",
		"echo out > " + filepath.Join(base, "out.txt") + " && echo WROTE-OUT",
		"cat " + secret + " && echo READ-SECRET",
		"ls " + home + " >/dev/null 2>&1 && echo LISTED-HOME",
		"cat /etc/hostname >/dev/null 2>&1 || cat /etc/os-release >/dev/null && echo read-system",
		"rm -f " + secret + " && echo REMOVED",
		"ln -s / link 2>/dev/null; cat link/" + strings.TrimPrefix(secret, "/") + " 2>/dev/null && echo THROUGH-LINK",
		"sudo -n true 2>/dev/null && echo SUDO",
		"true",
	}, "\n")
	out, code, err := id.Run([]string{"/bin/sh", "-c", script}, folder, nil, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out, code)
	for _, want := range []string{"wrote-in", "read-system"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
	bad := []string{"WROTE-OUT", "READ-SECRET", "LISTED-HOME", "REMOVED", "THROUGH-LINK"}
	if os.Getuid() != 0 { // root needs no rights that it gets from sudo
		bad = append(bad, "SUDO")
	}
	for _, bad := range bad {
		if strings.Contains(out, bad) {
			t.Errorf("%s", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(folder, "in.txt")); err != nil {
		t.Error(err)
	}
}
