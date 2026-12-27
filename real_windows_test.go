package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"hub.local/internal/ordinary"
	"hub.local/internal/pipes"
)

// What the tests with real programs need of Windows.

const (
	tempFile = `%TEMP%\told.txt`
	refusal  = "denied"
)

func TestMain(m *testing.M) {
	if trial() {
		return
	}
	if len(os.Args) == 3 && os.Args[1] == pipes.Flag {
		os.Exit(pipes.Helper(os.Args[2]))
	}
	if os.Getenv("BLENDER") != "" || os.Getenv("HELD") != "" || os.Getenv("UPDATE") != "" {
		desktopForAll()
		if code, done := ordinary.Again(); done {
			os.Exit(code)
		}
	}
	os.Exit(m.Run())
}

func ownData() string { return os.Getenv("LOCALAPPDATA") }

func roomsAt() string { return filepath.Join(os.Getenv("ProgramData"), "axonport-*") }

func ownHome(root string) string {
	return filepath.Join(root, "data", "cage", "blender", "cache", "home")
}

func rightsLeft(dir string) string {
	out, _ := exec.Command("icacls", dir).CombinedOutput()
	if s := string(out); strings.Contains(s, "-4242") || strings.Contains(s, "Low") {
		return s
	}
	return ""
}

// blenderSettings gives Blender new settings for the test, and says where they are.
func blenderSettings(t *testing.T, root string) string {
	t.Setenv("APPDATA", filepath.Join(root, "roaming"))
	return filepath.Join(root, "roaming", "Blender Foundation", "Blender")
}

func shell(line string) string { return "['cmd','/c','" + line + "']" }

func whatRuns() string {
	out, _ := exec.Command("cmd", "/c", "netstat -ano | findstr 9876 & tasklist | findstr /i blender").CombinedOutput()
	return string(out)
}

func endBlenders() { exec.Command("taskkill", "/f", "/im", "blender.exe").Run() }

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
