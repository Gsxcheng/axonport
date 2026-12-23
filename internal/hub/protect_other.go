//go:build !windows

package hub

import "errors"

// Outside Windows the secrets file relies on its permissions (0600).
func protect(b []byte) ([]byte, bool, error) { return b, false, nil }

func unprotect([]byte) ([]byte, error) {
	return nil, errors.New("this secret was stored on Windows")
}
