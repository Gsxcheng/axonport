package proc

import (
	"bytes"
	"encoding/binary"
	"syscall"
	"time"
	"unsafe"
)

// Info is the system call behind libproc. It says how much it wrote to b.
func Info(call, pid, flavor, arg uintptr, b []byte) int {
	const number = 336 // SYS_proc_info
	n, _, e := syscall.Syscall6(number, call, pid, flavor, arg, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if e != 0 {
		return 0
	}
	return int(n)
}

// Pids lists everything that runs.
func Pids() (out []uint32) {
	const listPids, all = 1, 1
	b := make([]byte, 4*8192)
	b = b[:Info(listPids, all, 0, 0, b)]
	for ; len(b) >= 4; b = b[4:] {
		if pid := binary.LittleEndian.Uint32(b); pid != 0 {
			out = append(out, pid)
		}
	}
	return out
}

const pidInfo = 2

// Path is the program that a process runs.
func Path(pid uint32) string {
	const path = 11 // PROC_PIDPATHINFO
	b := make([]byte, 4096)
	Info(pidInfo, uintptr(pid), path, 0, b)
	p, _, _ := bytes.Cut(b, []byte{0})
	return string(p)
}

// Began is when a process was started.
func Began(pid uint32) time.Time {
	const basic = 3 // PROC_PIDTBSDINFO, struct proc_bsdinfo of sys/proc_info.h
	b := make([]byte, 136)
	if Info(pidInfo, uintptr(pid), basic, 0, b) < len(b) {
		return time.Time{}
	}
	return time.Unix(int64(binary.LittleEndian.Uint64(b[120:])), 0)
}
