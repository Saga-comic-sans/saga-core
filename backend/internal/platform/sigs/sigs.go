package sigs

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

const Algorithm = "ecdsa-p256-sha256"

var ErrInvalid = errors.New("sigs: invalid signature")

type Sidecar struct {
	Algorithm       string    `json:"algorithm"`
	Owner           string    `json:"owner"`
	File            string    `json:"file"`
	PlaintextSHA256 string    `json:"plaintext_sha256"`
	CipherSHA256    string    `json:"cipher_sha256"`
	Size            int64     `json:"size"`
	SignedAt        time.Time `json:"signed_at"`
	Chain           []string  `json:"chain"`
	Signature       string    `json:"signature"`
}

func (s Sidecar) message() []byte {
	return []byte(strings.Join([]string{
		Algorithm, s.Owner, s.File, s.PlaintextSHA256, s.CipherSHA256,
		fmt.Sprint(s.Size), s.SignedAt.UTC().Format(time.RFC3339Nano),
	}, "\n"))
}

type Signer struct {
	key   crypto.Signer
	chain []*x509.Certificate
	node  string
}

func NewSigner(chainFile, keyFile string) (*Signer, error) {
	kp, err := tls.LoadX509KeyPair(chainFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("sigs: load key pair: %w", err)
	}
	key, ok := kp.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("sigs: the backup key must be ECDSA")
	}
	var chain []*x509.Certificate
	for _, der := range kp.Certificate {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("sigs: parse chain: %w", err)
		}
		chain = append(chain, c)
	}
	node, svc, err := mtls.PeerNodeID(chain[0])
	if err != nil {
		return nil, err
	}
	if svc != "backup" {
		return nil, fmt.Errorf("sigs: signing certificate is %s/%s, want a backup identity", node, svc)
	}
	return &Signer{key: key, chain: chain, node: node}, nil
}

func (s *Signer) Node() string { return s.node }

func (s *Signer) Sign(sc Sidecar, now time.Time) (Sidecar, error) {
	sc.Algorithm, sc.Owner, sc.SignedAt, sc.Chain, sc.Signature = Algorithm, s.node, now.UTC(), nil, ""
	for _, c := range s.chain {
		sc.Chain = append(sc.Chain, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})))
	}
	digest := sha256.Sum256(sc.message())
	sig, err := ecdsa.SignASN1(rand.Reader, s.key.(*ecdsa.PrivateKey), digest[:])
	if err != nil {
		return Sidecar{}, err
	}
	sc.Signature = hex.EncodeToString(sig)
	return sc, nil
}

type Revoked func(chain []*x509.Certificate) error

func Verify(sc Sidecar, cipherSHA256 string, roots *x509.CertPool, wantNode string, revoked Revoked) error {
	if sc.Algorithm != Algorithm {
		return fmt.Errorf("%w: algorithm %q", ErrInvalid, sc.Algorithm)
	}
	if sc.CipherSHA256 != cipherSHA256 {
		return fmt.Errorf("%w: content digest does not match the sidecar", ErrInvalid)
	}
	if sc.Owner != wantNode {
		return fmt.Errorf("%w: signed for %s, want %s", ErrInvalid, sc.Owner, wantNode)
	}
	if len(sc.Chain) == 0 {
		return fmt.Errorf("%w: no signing chain", ErrInvalid)
	}
	var certs []*x509.Certificate
	for _, p := range sc.Chain {
		b, _ := pem.Decode([]byte(p))
		if b == nil {
			return fmt.Errorf("%w: bad chain", ErrInvalid)
		}
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		certs = append(certs, c)
	}
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	chains, err := certs[0].Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: inter, CurrentTime: sc.SignedAt,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		return fmt.Errorf("%w: chain: %v", ErrInvalid, err)
	}
	if revoked != nil {
		if err := revoked(chains[0]); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	node, svc, err := mtls.PeerNodeID(certs[0])
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if node != wantNode || svc != "backup" {
		return fmt.Errorf("%w: signed by %s/%s, want %s/backup", ErrInvalid, node, svc, wantNode)
	}
	pub, ok := certs[0].PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("%w: signing key is not ECDSA", ErrInvalid)
	}
	sig, err := hex.DecodeString(sc.Signature)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	digest := sha256.Sum256(sc.message())
	if !ecdsa.VerifyASN1(pub, digest[:], sig) {
		return fmt.Errorf("%w: signature does not verify", ErrInvalid)
	}
	return nil
}
