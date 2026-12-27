//go:build !windows

package pipes

import (
	"errors"
	"io/fs"
	"os/exec"
)

// Only for the tests: elsewhere Node.js needs no help.

// Errors as Node.js numbers them on Linux.
const (
	notFound   = -2  // ENOENT
	noAccess   = -13 // EACCES
	badRequest = -22 // EINVAL
	unknown    = -5
)

func find(name string) (string, int) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", notFound
	}
	return p, 0
}

func prepare(*exec.Cmd, ask) {}

func launch(c *exec.Cmd) (func(), error) { return func() {}, c.Start() }

func number(err error) int {
	if errors.Is(err, fs.ErrPermission) {
		return noAccess
	}
	return unknown
}
