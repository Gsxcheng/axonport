package cage

import (
	"encoding/binary"
	"net"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var tcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

type socket struct {
	local, remote netip.AddrPort
	state, pid    uint32
}

// over is a connection that its program here has hung up. Windows keeps those
// for up to some minutes, under the number of a program that may have ended.
func (s socket) over() bool {
	switch s.state {
	case 1, 6, 7, 9, 10, 11, 12: // closed, both waits for the end, closing, last word, time wait, deleted
		return true
	}
	return false
}

func ended(pid uint32) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return err == windows.ERROR_INVALID_PARAMETER // there is none
	}
	defer windows.CloseHandle(h)
	r, err := windows.WaitForSingleObject(h, 0)
	return err == nil && r == windows.WAIT_OBJECT_0
}

// sockets lists every TCP connection and listener of this computer.
func sockets() (out []socket, err error) {
	for _, v6 := range []bool{false, true} {
		family, row := uintptr(windows.AF_INET), 24
		if v6 {
			family, row = windows.AF_INET6, 56
		}
		const ownerAll = 5
		var b []byte
		n := uint32(16 << 10)
		for range 8 {
			b = make([]byte, n)
			r, _, _ := tcpTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, family, ownerAll, 0)
			if r == 0 {
				err = nil
				break
			}
			if err = windows.Errno(r); err != windows.ERROR_INSUFFICIENT_BUFFER {
				return nil, err
			}
			n += 4 << 10 // it may grow meanwhile
		}
		if err != nil {
			return nil, err
		}
		u32, port := binary.LittleEndian.Uint32, func(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
		for i, at := 0, b[4:]; i < int(u32(b)) && len(at) >= row; i, at = i+1, at[row:] {
			var s socket
			if v6 { // address, scope, port, address, scope, port, state, pid
				s.local = netip.AddrPortFrom(netip.AddrFrom16([16]byte(at[0:16])).Unmap(), port(at[20:]))
				s.remote = netip.AddrPortFrom(netip.AddrFrom16([16]byte(at[24:40])).Unmap(), port(at[44:]))
				s.state, s.pid = u32(at[48:]), u32(at[52:])
			} else { // state, address, port, address, port, pid
				s.local = netip.AddrPortFrom(netip.AddrFrom4([4]byte(at[4:8])), port(at[8:]))
				s.remote = netip.AddrPortFrom(netip.AddrFrom4([4]byte(at[12:16])), port(at[16:]))
				s.state, s.pid = u32(at), u32(at[20:])
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// Port says who has a port of this computer. Several programs can listen on
// one, so all of them count, and all that still talk from it.
func (id ID) Port(port int) (Port, error) {
	all, err := sockets()
	if err != nil {
		return Others, err
	}
	who := Free
	known := map[uint32]bool{}
	for _, s := range all {
		if int(s.local.Port()) != port || s.pid == 0 { // 0: closed already, and only waits
			continue
		}
		if s.over() && ended(s.pid) {
			continue
		}
		in, ok := known[s.pid]
		if !ok {
			in = inside(s.pid, id)
			known[s.pid] = in
		}
		if !in {
			return Others, nil
		}
		who = Inside
	}
	return who, nil
}

// Caged says whether the other end of a connection to this program is a
// program in any cage. The addresses are as the server sees them.
func Caged(remote, local string) bool {
	r, err1 := parse(remote)
	l, err2 := parse(local)
	if err1 != nil || err2 != nil {
		return true
	}
	if !r.Addr().IsLoopback() && r.Addr() != l.Addr() {
		return false // from another computer
	}
	open := false
	for range 3 {
		all, err := sockets()
		if err != nil {
			return true
		}
		open = false
		for _, s := range all {
			if s.local == r && s.remote == l && s.pid != 0 {
				return inside(s.pid, "")
			}
			const established = 5
			open = open || s.local == l && s.remote == r && s.state == established
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Our end is open, and Windows knows no program at the other: it comes
	// from a system beside this one, such as Linux in WSL. A program in a cage
	// is always listed. What has hung up already misses no answer.
	return !open
}

func parse(a string) (netip.AddrPort, error) {
	if h, p, err := net.SplitHostPort(a); err == nil {
		a = net.JoinHostPort(h, p)
	}
	p, err := netip.ParseAddrPort(a)
	return netip.AddrPortFrom(p.Addr().Unmap(), p.Port()), err
}

// Guard keeps programs in a cage from ending this one.
func Guard() error {
	sd, err := windows.SecurityDescriptorFromString("S:(ML;;NWNRNX;;;ME)")
	if err != nil {
		return err
	}
	return windows.SetKernelObjectSecurity(windows.CurrentProcess(), windows.LABEL_SECURITY_INFORMATION, sd)
}
