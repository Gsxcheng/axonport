//go:build !windows && !darwin && !linux

package cage

import (
	"os/exec"
	"time"
)

const Supported = false

func (ID) Open(string) ([]string, error) { return nil, ErrUnsupported }
func (ID) Close(string) error            { return ErrUnsupported }
func (ID) Add(string, []string) error    { return ErrUnsupported }
func (ID) Lend(string) error             { return ErrUnsupported }
func (ID) Start([]string, string, map[string]string) (int, error) {
	return 0, ErrUnsupported
}
func (ID) Run([]string, string, map[string]string, time.Duration) (string, int, error) {
	return "", 0, ErrUnsupported
}
func Shut(string, bool, []string) error    { return ErrUnsupported }
func Unshut(string) error                  { return ErrUnsupported }
func Rights(string) string                 { return "" }
func (ID) Room() (string, error)           { return "", ErrUnsupported }
func (ID) Enter(*exec.Cmd) (func(), error) { return nil, ErrUnsupported }
func (ID) Port(int) (Port, error)          { return Others, ErrUnsupported }
func Caged(remote, local string) bool      { return false }
func Fits(string) error                    { return ErrUnsupported }
func Guard() error                         { return nil }

func inside(uint32, ID) bool { return false }

func own() []string { return nil }
