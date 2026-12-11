package mtls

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
	"testing"
	"time"
)

// testCA is an in-memory CA for tests (root or node intermediate).
type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func nextSerial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		panic(err)
	}
	return n
}

func sign(t *testing.T, tmpl *x509.Certificate, parent *testCA, pub, signer *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	parentCert, parentKey := tmpl, signer
	if parent != nil {
		parentCert, parentKey = parent.cert, parent.key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parentCert, &pub.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// newRoot mirrors the root profile of deploy/pki/pki.sh.
func newRoot(t *testing.T) *testCA {
	t.Helper()
	k := newKey(t)
	tmpl := &x509.Certificate{
		SerialNumber:          nextSerial(),
		Subject:               pkix.Name{CommonName: "saga root CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            1,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	return &testCA{cert: sign(t, tmpl, nil, k, k), key: k}
}

// newIntermediate mirrors the node intermediate profile (pathlen 0, permitted <node>.saga).
func newIntermediate(t *testing.T, root *testCA, node string) *testCA {
	t.Helper()
	k := newKey(t)
	tmpl := &x509.Certificate{
		SerialNumber:                nextSerial(),
		Subject:                     pkix.Name{CommonName: node + " CA"},
		NotBefore:                   time.Now().Add(-time.Hour),
		NotAfter:                    time.Now().Add(24 * time.Hour),
		IsCA:                        true,
		BasicConstraintsValid:       true,
		MaxPathLen:                  0,
		MaxPathLenZero:              true,
		KeyUsage:                    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         []string{node + ".saga"},
	}
	return &testCA{cert: sign(t, tmpl, root, k, nil), key: k}
}

// leafSpec describes a service certificate; dns and uri default to the
// service's own names.
type leafSpec struct {
	node, service string
	dns           []string
	uris          []string
}

// newLeaf mirrors the service cert profile and returns the cert and key.
func newLeaf(t *testing.T, ca *testCA, s leafSpec) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	if s.dns == nil {
		s.dns = []string{s.service + "." + s.node + ".saga"}
	}
	if s.uris == nil {
		s.uris = []string{"spiffe://saga/" + s.node + "/" + s.service}
	}
	var uris []*url.URL
	for _, raw := range s.uris {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		uris = append(uris, u)
	}
	k := newKey(t)
	tmpl := &x509.Certificate{
		SerialNumber:          nextSerial(),
		Subject:               pkix.Name{CommonName: s.dns[0]},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:              s.dns,
		URIs:                  uris,
	}
	return sign(t, tmpl, ca, k, nil), k
}

// files are the paths a service is configured with.
type files struct{ chain, key, root string }

func pemCert(c *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeService writes a chain file (leaf, then the intermediates given), a
// key file and the root file into dir.
func writeService(t *testing.T, dir string, root *testCA, leaf *x509.Certificate, key *ecdsa.PrivateKey, intermediates ...*testCA) files {
	t.Helper()
	f := files{
		chain: filepath.Join(dir, "svc.chain.crt"),
		key:   filepath.Join(dir, "svc.key"),
		root:  filepath.Join(dir, "root.crt"),
	}
	chain := pemCert(leaf)
	for _, ca := range intermediates {
		chain = append(chain, pemCert(ca.cert)...)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.chain, chain)
	writeFile(t, f.key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	writeFile(t, f.root, pemCert(root.cert))
	return f
}

// service issues a cert for node/service under ca and writes its files.
func service(t *testing.T, root, ca *testCA, node, svc string) files {
	t.Helper()
	leaf, key := newLeaf(t, ca, leafSpec{node: node, service: svc})
	return writeService(t, t.TempDir(), root, leaf, key, ca)
}
