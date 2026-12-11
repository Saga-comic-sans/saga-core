package sigs

import (
	"crypto/x509"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/platform/testpki"
)

func TestSignVerify(t *testing.T) {
	root := testpki.NewRoot(t)
	inter := root.Intermediate(t, "node-a")
	backup := inter.Leaf(t, root, "node-a", "backup")
	s, err := NewSigner(backup.Cert, backup.Key)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := s.Sign(Sidecar{File: "000000010000000000000003", PlaintextSHA256: "aa", CipherSHA256: "bb", Size: 42}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(sc, "bb", root.Pool(), "node-a", nil); err != nil {
		t.Fatalf("valid sidecar: %v", err)
	}

	tampered := sc
	tampered.File = "000000010000000000000004"
	other := testpki.NewRoot(t)
	grpcFiles := root.Service(t, "node-a", "grpc")
	if _, err := NewSigner(grpcFiles.Cert, grpcFiles.Key); err == nil {
		t.Fatal("a grpc identity may not sign backups")
	}
	tests := []struct {
		name   string
		sc     Sidecar
		digest string
		roots  *x509.CertPool
		node   string
		rev    Revoked
	}{
		{"content changed", sc, "cc", root.Pool(), "node-a", nil},
		{"sidecar edited", tampered, "bb", root.Pool(), "node-a", nil},
		{"another owner", sc, "bb", root.Pool(), "node-b", nil},
		{"another root", sc, "bb", other.Pool(), "node-a", nil},
		{"revoked", sc, "bb", root.Pool(), "node-a", func([]*x509.Certificate) error { return errors.New("revoked") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Verify(tt.sc, tt.digest, tt.roots, tt.node, tt.rev); !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}
