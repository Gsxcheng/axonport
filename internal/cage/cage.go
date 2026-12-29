// Package cage starts a program that the system itself keeps out of the user's
// other files. This describes Windows; for the Mac see start_darwin.go.
//
// The program gets a restricted token at low integrity. Windows then checks
// every access twice: once for the user, and once for a short list of
// identities that holds everybody who uses this computer and an identity that
// exists for this one cage. So it can use what every user of the computer can
// read, such as Windows itself and installed programs, and it can use the
// folders that were opened for its own identity. What Windows keeps for the
// user alone, such as the desktop, documents and what programs store for them,
// it cannot even read. Because of the low integrity it can write nowhere else
// and cannot reach into other programs.
//
// This does not hold the network, and not files that every user of the
// computer may read, which is common on a second drive. Where the user's own
// folders are like that, too, Shut closes them.
package cage

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"time"
)

var ErrUnsupported = errors.New("only on Windows, macOS and Linux")

// ID is the identity of one cage, as a Windows SID. Elsewhere it is just a name.
type ID string

// New makes an identity that no user and no program has.
func New() ID {
	var b [12]byte
	rand.Read(b[:])
	return ID(fmt.Sprintf("S-1-5-21-%d-%d-%d-4242", binary.LittleEndian.Uint32(b[0:]), binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:])))
}

// Port says who listens on or talks from a port of this computer.
type Port int

const (
	Free   Port = iota // nobody
	Inside             // only programs in the cage
	Others             // someone else, too
)

type listener struct{ net.Listener }

// Listener turns programs in a cage away. This program could let them out, so
// it does not talk to them.
func Listener(l net.Listener) net.Listener { return listener{l} }

func (l listener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || !Caged(c.RemoteAddr().String(), c.LocalAddr().String()) {
			return c, err
		}
		c.Close()
	}
}

// System is this package as something that can be passed around.
type System struct{}

func (System) New() ID                                     { return New() }
func (System) Own() []string                               { return own() }
func (System) Fits(dir string) error                       { return Fits(dir) }
func (System) Open(id ID, dir string) ([]string, error)    { return id.Open(dir) }
func (System) Holds(id ID, pid uint32) bool                { return inside(pid, id) }
func (System) Lend(id ID, path string) error               { return id.Lend(path) }
func (System) Add(id ID, dir string, names []string) error { return id.Add(dir, names) }
func (System) Close(id ID, dir string) error               { return id.Close(dir) }
func (System) Unshut(dir string) error                     { return Unshut(dir) }
func (System) Rights(dir string) string                    { return Rights(dir) }
func (System) Shut(dir string, deep bool, but []string) error {
	return Shut(dir, deep, but)
}
func (System) Port(id ID, port int) (Port, error)       { return id.Port(port) }
func (System) Room(id ID) (string, error)               { return id.Room() }
func (System) Enter(id ID, c *exec.Cmd) (func(), error) { return id.Enter(c) }
func (System) Start(id ID, args []string, dir string, env map[string]string) (int, error) {
	return id.Start(args, dir, env)
}
func (System) Run(id ID, args []string, dir string, env map[string]string, most time.Duration) (string, int, error) {
	return id.Run(args, dir, env, most)
}
