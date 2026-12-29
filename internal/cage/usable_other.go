//go:build !linux

package cage

// Usable says whether jobs can be held in a folder here.
func Usable() error {
	if !Supported {
		return ErrUnsupported
	}
	return nil
}
