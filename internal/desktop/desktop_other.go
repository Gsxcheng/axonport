//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
)

func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

func OpenPage(url string) error {
	fmt.Println("Open this address once, on this computer:\n  " + url)
	return exec.Command(opener(), url).Start()
}

func LetFront()                   {}
func OpenFolder(dir string) error { return exec.Command(opener(), dir).Start() }
func PickFolder(string, string) (string, error) {
	return "", errors.New("not supported on this system yet")
}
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

func Wait(quit <-chan struct{}) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case <-quit:
	}
}

// Shortcut is only there on Windows, as project folders are.
func Shortcut(name, exe, args, icon string) error { return errors.ErrUnsupported }
