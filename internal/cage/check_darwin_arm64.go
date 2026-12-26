package cage

import (
	"runtime"

	"github.com/ebitengine/purego"
)

// check calls sandbox_check, which takes its last argument as one of a list of
// any length. On these processors such arguments lie on the stack, where the
// ninth of an ordinary call goes.
func check(f, pid, op, kind, name uintptr) uintptr {
	r, _, _ := purego.SyscallN(f, pid, op, kind, 0, 0, 0, 0, 0, name)
	runtime.KeepAlive(op)
	return r
}
