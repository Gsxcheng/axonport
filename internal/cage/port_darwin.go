package cage

import (
	"encoding/binary"
	"net"
	"net/netip"
	"strconv"
	"time"

	"hub.local/internal/proc"
)

type socket struct {
	pid           uint32
	local, remote netip.AddrPort
	state         int32 // 1 listens, 4 is connected
}

// sockets lists the TCP connections and listeners of this user's programs.
func sockets() (out []socket) {
	const pidInfo, fdInfo = 2, 3
	fds, one := make([]byte, 8*4096), make([]byte, 792)
	for _, pid := range proc.Pids() {
		list := fds[:proc.Info(pidInfo, uintptr(pid), 1, 0, fds)] // PROC_PIDLISTFDS
		for ; len(list) >= 8; list = list[8:] {
			if binary.LittleEndian.Uint32(list[4:]) != 2 { // PROX_FDTYPE_SOCKET
				continue
			}
			if n := proc.Info(fdInfo, uintptr(pid), 3, uintptr(binary.LittleEndian.Uint32(list)), one); n < 348 { // PROC_PIDFDSOCKETINFO
				continue
			}
			// struct socket_fdinfo of sys/proc_info.h
			if binary.LittleEndian.Uint32(one[256:]) != 2 { // SOCKINFO_TCP
				continue
			}
			port := func(at int) uint16 { return binary.BigEndian.Uint16(one[at:]) }
			addr := func(at int) netip.Addr {
				if one[288]&1 != 0 { // INI_IPV4
					return netip.AddrFrom4([4]byte(one[at+12:]))
				}
				return netip.AddrFrom16([16]byte(one[at:])).Unmap()
			}
			out = append(out, socket{pid: pid, remote: netip.AddrPortFrom(addr(296), port(264)), local: netip.AddrPortFrom(addr(312), port(268)),
				state: int32(binary.LittleEndian.Uint32(one[344:]))})
		}
	}
	return out
}

// Port says who has a port of this computer.
func (id ID) Port(port int) (Port, error) {
	who := Free
	for _, s := range sockets() {
		if int(s.local.Port()) != port || s.state != 1 && s.state != 4 {
			continue
		}
		if !inside(s.pid, id) {
			return Others, nil
		}
		who = Inside
	}
	if who == Free { // a program of another user is not in the list
		if c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond); err == nil {
			c.Close()
			return Others, nil
		}
	}
	return who, nil
}

// Caged says whether the other end of a connection to this program is a program
// in any cage. The addresses are as the server sees them. A program in a cage
// runs as this user and is always listed.
func Caged(remote, local string) bool {
	r, err1 := netip.ParseAddrPort(remote)
	l, err2 := netip.ParseAddrPort(local)
	if err1 != nil || err2 != nil {
		return true
	}
	r, l = netip.AddrPortFrom(r.Addr().Unmap(), r.Port()), netip.AddrPortFrom(l.Addr().Unmap(), l.Port())
	if !r.Addr().IsLoopback() && r.Addr() != l.Addr() {
		return false // from another computer
	}
	for _, s := range sockets() {
		if s.local == r && s.remote == l && inside(s.pid, "") {
			return true
		}
	}
	return false
}
