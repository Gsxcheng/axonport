//go:build !darwin

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"hub.local/internal/brand"
)

const (
	mine     = File // of the files in a release
	ordinary = `D:\` + brand.ID
)

// part of a release is for this system.
func (r *Release) part() bool { return true }

// Whole is what gets replaced: the program itself.
func Whole(exe string) (path string, can bool) { return exe, true }

func program(whole string) string { return whole }

// beside is where a new version waits to take the place of this one.
func beside(whole string) string { return filepath.Join(filepath.Dir(whole), brand.ID+".new.exe") }

func parted(whole string) (stem, end string) {
	end = filepath.Ext(whole)
	return strings.TrimSuffix(whole, end) + ".old", end
}

// put writes the checked file of a release to its place.
func put(b []byte, to string) error {
	os.Remove(to)
	return os.WriteFile(to, b, 0o755)
}

func apart(*exec.Cmd) {}
