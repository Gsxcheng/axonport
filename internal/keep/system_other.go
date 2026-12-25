//go:build !windows

package keep

import (
	"errors"
	"io/fs"
)

func spare(string) (int64, bool) { return 0, false }
func busy(err error) bool        { return errors.Is(err, fs.ErrPermission) }
