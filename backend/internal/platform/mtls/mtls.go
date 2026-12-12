package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

type RevocationChecker interface {
	CheckRevocation(chain []*x509.Certificate) error
}

type AllowAll struct{}

func (AllowAll) CheckRevocation([]*x509.Certificate) error { return nil }

type PeerCheck func(peer *x509.Certificate) error

type Option func(*options)

type options struct {
	revocation  RevocationChecker
	checks      []PeerCheck
	chainChecks []ChainCheck
}

type ChainCheck func(chain []*x509.Certificate) error

func WithChainCheck(c ChainCheck) Option {
	return func(o *options) { o.chainChecks = append(o.chainChecks, c) }
}

func WithRevocation(c RevocationChecker) Option {
	return func(o *options) { o.revocation = c }
}

func WithPeerCheck(c PeerCheck) Option {
	return func(o *options) { o.checks = append(o.checks, c) }
}

var ErrNoVerifiedChain = errors.New("mtls: peer presented no verified certificate chain")

func ServerConfig(chainFile, keyFile, rootFile string, opts ...Option) (*tls.Config, error) {
	kp, roots, o, err := load(chainFile, keyFile, rootFile, opts)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs:  roots,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return kp.get()
		},
		VerifyConnection: o.verify,
	}, nil
}

func ClientConfig(chainFile, keyFile, rootFile, serverName string, opts ...Option) (*tls.Config, error) {
	if serverName == "" {
		return nil, errors.New("mtls: server name is required")
	}
	kp, roots, o, err := load(chainFile, keyFile, rootFile, opts)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		RootCAs:    roots,
		ServerName: serverName,
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
			return kp.get()
		},
		VerifyConnection: o.verify,
	}, nil
}

func load(chainFile, keyFile, rootFile string, opts []Option) (*keyPair, *x509.CertPool, *options, error) {
	o := &options{revocation: AllowAll{}}
	for _, opt := range opts {
		opt(o)
	}
	roots, err := loadRoots(rootFile)
	if err != nil {
		return nil, nil, nil, err
	}
	kp := &keyPair{chainFile: chainFile, keyFile: keyFile}
	if _, err := kp.get(); err != nil {
		return nil, nil, nil, err
	}
	return kp, roots, o, nil
}

func (o *options) verify(cs tls.ConnectionState) error {
	if len(cs.VerifiedChains) == 0 || len(cs.VerifiedChains[0]) == 0 {
		return ErrNoVerifiedChain
	}
	chain := cs.VerifiedChains[0]
	if err := o.revocation.CheckRevocation(chain); err != nil {
		return fmt.Errorf("mtls: peer revoked: %w", err)
	}
	for _, check := range o.checks {
		if err := check(chain[0]); err != nil {
			return err
		}
	}
	for _, check := range o.chainChecks {
		if err := check(chain); err != nil {
			return err
		}
	}
	return nil
}

func loadRoots(rootFile string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(rootFile)
	if err != nil {
		return nil, fmt.Errorf("mtls: read root: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("mtls: no certificate in %s", rootFile)
	}
	return pool, nil
}

type keyPair struct {
	chainFile, keyFile string

	mu       sync.Mutex
	cert     *tls.Certificate
	chainMod time.Time
	keyMod   time.Time
}

func (k *keyPair) get() (*tls.Certificate, error) {
	chainMod, chainErr := modTime(k.chainFile)
	keyMod, keyErr := modTime(k.keyFile)

	k.mu.Lock()
	defer k.mu.Unlock()
	if err := errors.Join(chainErr, keyErr); err != nil {
		if k.cert != nil {
			return k.cert, nil
		}
		return nil, fmt.Errorf("mtls: stat key pair: %w", err)
	}
	if k.cert != nil && chainMod.Equal(k.chainMod) && keyMod.Equal(k.keyMod) {
		return k.cert, nil
	}
	cert, err := tls.LoadX509KeyPair(k.chainFile, k.keyFile)
	if err != nil {
		if k.cert != nil {
			return k.cert, nil
		}
		return nil, fmt.Errorf("mtls: load key pair: %w", err)
	}
	k.cert, k.chainMod, k.keyMod = &cert, chainMod, keyMod
	return k.cert, nil
}

func modTime(path string) (time.Time, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return fi.ModTime(), nil
}

func LoadRoots(rootFile string) (*x509.CertPool, error) { return loadRoots(rootFile) }
