package pair

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net"
	"net/netip"
)

// NewCode is six digits that the user carries from one screen to the other.
func NewCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// proof shows that whoever sent it knows the code and has seen both
// certificates. A computer in the middle has other certificates, so its proof
// would not fit, and the code is no good after a few wrong tries.
func proof(code, role, first, second string) string {
	m := hmac.New(sha256.New, []byte("axonport pairing\x00"+code))
	m.Write([]byte(role + "\x00" + first + "\x00" + second))
	return hex.EncodeToString(m.Sum(nil))
}

func fits(a, b string) bool { return hmac.Equal([]byte(a), []byte(b)) }

var tailscale = netip.MustParsePrefix("100.64.0.0/10")

// Near says whether an address can only be in a home or office network, on
// this computer, or in a private network such as Tailscale. Nobody from the
// internet comes from one.
func Near(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailscale.Contains(ip)
}

// listener turns away everyone who is not near.
type listener struct{ net.Listener }

func (l listener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil || Near(c.RemoteAddr().String()) {
			return c, err
		}
		c.Close()
	}
}
