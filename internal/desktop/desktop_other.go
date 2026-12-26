//go:build !windows && !darwin

package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func OpenPage(url string) error {
	fmt.Println("Open this address once, on this computer:\n  " + url)
	return exec.Command("xdg-open", url).Start()
}

func LetFront()                   {}
func OpenFolder(dir string) error { return exec.Command("xdg-open", dir).Start() }
func PickFolder(string, string) (string, error) {
	return "", errors.New("not supported on this system yet")
}

// Misplaced is for the Mac, where a downloaded app has to be moved first.
func Misplaced(string) string { return "" }

func LoginStart() (on, can bool)         { return false, false }
func SetLoginStart(bool, []string) error { return errors.New("not supported on this system yet") }
func KeepLoginStart([]string) error      { return nil }
func MoveLoginStart(_, _ []string) error { return nil }
func Alert(text string)                  { fmt.Fprintln(os.Stderr, text) }

// Tray has no icon here yet; it waits for a signal or for quit.
func Tray(t TrayOptions, quit <-chan struct{}) {
	t.Ready()
	Wait(quit)
}

// Shortcut is only there on Windows, as project folders are.
func Shortcut(name, exe, args, icon string) error { return errors.ErrUnsupported }
