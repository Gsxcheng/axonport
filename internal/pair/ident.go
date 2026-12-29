// Package pair lets one AxonPort use another computer that runs AxonPort too.
//
// The computer the user sits at is the main one; the one that does the work is
// the helper. They meet once: the helper shows a code for a few minutes, the
// main computer is given it, and the user says yes on the helper. From then on
// each knows the other by the fingerprint of its certificate, and talks to no
// one else. The helper runs commands only in one folder that the user chose,
// held there by the system (see the package cage).
package pair

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// Self is this computer as the other one sees it.
type Self struct {
	Cert tls.Certificate
	FP   string // the fingerprint of its certificate
}

// LoadSelf reads this computer's key, or makes one the first time. It never
// leaves the data folder, and nothing else is made from it.
func LoadSelf(dir string) (*Self, error) {
	file := filepath.Join(dir, "self.pem")
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if b, err = newKey(); err == nil {
			if err = os.MkdirAll(dir, 0o700); err == nil {
				err = os.WriteFile(file, b, 0o600)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	c, err := tls.X509KeyPair(b, b)
	if err != nil {
		return nil, err
	}
	return &Self{Cert: c, FP: Fingerprint(c.Certificate[0])}, nil
}

func newKey() ([]byte, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: "axonport"}, DNSNames: []string{"axonport.pair"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(50, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if err != nil {
		return nil, err
	}
	key, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: key})...), nil
}

// Fingerprint names a certificate.
func Fingerprint(der []byte) string {
	s := sha256.Sum256(der)
	return hex.EncodeToString(s[:])
}

// Short is the part of a fingerprint that names a peer in files and plugin ids.
func Short(fp string) string {
	if len(fp) < 10 {
		return fp
	}
	return fp[:10]
}
