package testpki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type CA struct {
	Cert *x509.Certificate
	key  *ecdsa.PrivateKey
	Dir  string
}

type Files struct{ Cert, Key, Root string }

var serial atomic.Int64

func next() *big.Int { return big.NewInt(serial.Add(1)) }

func NewRoot(t testing.TB) *CA {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: next(), Subject: pkix.Name{CommonName: "saga test root"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "root.crt"), "CERTIFICATE", der)
	return &CA{Cert: cert, key: key, Dir: dir}
}

func (r *CA) RootFile() string { return filepath.Join(r.Dir, "root.crt") }

func (r *CA) Pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(r.Cert)
	return p
}

func (r *CA) sign(t testing.TB, tmpl *x509.Certificate, pub any) *x509.Certificate {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, tmpl, r.Cert, pub, r.key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c
}

func (r *CA) Intermediate(t testing.TB, node string) *CA {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cert := r.sign(t, &x509.Certificate{
		SerialNumber: next(), Subject: pkix.Name{CommonName: node + " CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign,
	}, &key.PublicKey)
	return &CA{Cert: cert, key: key, Dir: r.Dir}
}

func (r *CA) Leaf(t testing.TB, root *CA, node, svc string) Files {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	u, _ := url.Parse("spiffe://saga/" + node + "/" + svc)
	cert := r.sign(t, &x509.Certificate{
		SerialNumber: next(), Subject: pkix.Name{CommonName: svc + "." + node + ".saga"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		URIs: []*url.URL{u}, DNSNames: []string{svc + "." + node + ".saga"}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}, &key.PublicKey)
	dir := t.TempDir()
	f := Files{Cert: filepath.Join(dir, svc+".chain.crt"), Key: filepath.Join(dir, svc+".key"), Root: root.RootFile()}
	chain := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: r.Cert.Raw})...)
	if err := os.WriteFile(f.Cert, chain, 0o600); err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(key)
	write(t, f.Key, "EC PRIVATE KEY", kb)
	return f
}

func (r *CA) Service(t testing.TB, node, svc string) Files {
	t.Helper()
	return r.Intermediate(t, node).Leaf(t, r, node, svc)
}

func write(t testing.TB, path, typ string, der []byte) {
	t.Helper()
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
}
