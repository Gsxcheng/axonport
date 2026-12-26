package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// What the tests with real programs need of a Mac.

const (
	tempFile = `"$TMPDIR/told.txt"`
	refusal  = "not permitted"
)

func TestMain(m *testing.M) {
	if !trial() {
		os.Exit(m.Run())
	}
}

func ownData() string { d, _ := os.UserConfigDir(); return d }

func roomsAt() string { return filepath.Join(ownData(), "axonport-rooms", "*") }

func ownHome(root string) string { return filepath.Join(root, "data", "cage", "blender") }

// Nothing is changed on the folder itself.
func rightsLeft(string) string { return "" }

// blenderSettings takes the settings of this user, who is one for tests.
func blenderSettings(t *testing.T, _ string) string {
	d := filepath.Join(ownData(), "Blender")
	if _, err := os.Stat(d); err == nil {
		t.Fatal("there are settings of Blender already: ", d)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func shell(line string) string { return "['/bin/sh','-c','" + line + "']" }

func whatRuns() string {
	out, _ := exec.Command("/bin/sh", "-c", "lsof -nP -iTCP:9876; pgrep -lf Blender").CombinedOutput()
	return string(out)
}

func endBlenders() { exec.Command("pkill", "-9", "-x", "Blender").Run() }
