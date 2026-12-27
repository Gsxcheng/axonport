//go:build !windows && !darwin

package blender

import "errors"

func Installed(func(string) bool) string { return "" }
func Opened() []Open                     { return nil }
func Leave(uint32) error                 { return errors.ErrUnsupported }
func Front(uint32)                       {}
