package cage

import "github.com/ebitengine/purego"

func check(f, pid, op, kind, name uintptr) uintptr {
	r, _, _ := purego.SyscallN(f, pid, op, kind, name)
	return r
}
