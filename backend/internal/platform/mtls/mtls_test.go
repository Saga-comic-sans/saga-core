package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// handshake runs one TLS handshake over loopback TCP and returns the server
// and client errors plus what the server saw of the peer.
func handshake(t *testing.T, server, client *tls.Config) (serverErr, clientErr error, peer *x509.Certificate) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	type result struct {
		err  error
		peer *x509.Certificate
	}
	done := make(chan result, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			done <- result{err: err}
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		tc := tls.Server(conn, server)
		err = tc.Handshake()
		var p *x509.Certificate
		if err == nil {
			// Read until the client closes so a client-side rejection surfaces.
			_, _ = tc.Read(make([]byte, 1))
			if certs := tc.ConnectionState().PeerCertificates; len(certs) > 0 {
				p = certs[0]
			}
		}
		done <- result{err: err, peer: p}
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	tc := tls.Client(conn, client)
	clientErr = tc.Handshake()
	if clientErr == nil {
		// In TLS 1.3 the server checks the client certificate after the
		// client's handshake returns; a read surfaces its alert.
		_ = tc.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		if _, err := tc.Read(make([]byte, 1)); err != nil && !isTimeout(err) {
			clientErr = err
		}
	}
	tc.Close()
	r := <-done
	return r.err, clientErr, r.peer
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func mustServer(t *testing.T, f files, opts ...Option) *tls.Config {
	t.Helper()
	c, err := ServerConfig(f.chain, f.key, f.root, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func mustClient(t *testing.T, f files, serverName string, opts ...Option) *tls.Config {
	t.Helper()
	c, err := ClientConfig(f.chain, f.key, f.root, serverName, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type revokeAll struct{}

func (revokeAll) CheckRevocation([]*x509.Certificate) error {
	return errors.New("on the revocation list")
}

func TestHandshake(t *testing.T) {
	t.Parallel()
	root := newRoot(t)
	caA := newIntermediate(t, root, "node-a")
	caB := newIntermediate(t, root, "node-b")
	serverA := service(t, root, caA, "node-a", "grpc")
	clientB := service(t, root, caB, "node-b", "grpc")
	backupB := service(t, root, caB, "node-b", "backup")

	otherRoot := newRoot(t)
	otherCA := newIntermediate(t, otherRoot, "node-b")
	// Signed under another root, but trusting the real one: the server must reject it.
	leafForeign, keyForeign := newLeaf(t, otherCA, leafSpec{node: "node-b", service: "grpc"})
	foreignB := writeService(t, t.TempDir(), root, leafForeign, keyForeign, otherCA)
	// Valid cert, but trusting another root: the client must reject the server.
	leafTrust, keyTrust := newLeaf(t, caB, leafSpec{node: "node-b", service: "grpc"})
	trustsOther := writeService(t, t.TempDir(), otherRoot, leafTrust, keyTrust, caB)

	// node-b presents its leaf without the intermediate: peers only have the root.
	leafB, keyB := newLeaf(t, caB, leafSpec{node: "node-b", service: "grpc"})
	noIntermediate := writeService(t, t.TempDir(), root, leafB, keyB)

	// node-a's intermediate signs a name outside node-a.saga.
	evilLeaf, evilKey := newLeaf(t, caA, leafSpec{node: "node-b", service: "grpc"})
	constraintViolation := writeService(t, t.TempDir(), root, evilLeaf, evilKey, caA)

	tests := []struct {
		name    string
		server  *tls.Config
		client  *tls.Config
		wantErr bool
	}{
		{
			name:   "valid chain on both sides",
			server: mustServer(t, serverA),
			client: mustClient(t, clientB, "grpc.node-a.saga"),
		},
		{
			name:    "client cert from another root",
			server:  mustServer(t, serverA),
			client:  mustClient(t, foreignB, "grpc.node-a.saga"),
			wantErr: true,
		},
		{
			name:    "client trusts another root",
			server:  mustServer(t, serverA),
			client:  mustClient(t, trustsOther, "grpc.node-a.saga"),
			wantErr: true,
		},
		{
			name:    "client omits its intermediate",
			server:  mustServer(t, serverA),
			client:  mustClient(t, noIntermediate, "grpc.node-a.saga"),
			wantErr: true,
		},
		{
			name:    "wrong server name",
			server:  mustServer(t, serverA),
			client:  mustClient(t, clientB, "grpc.node-c.saga"),
			wantErr: true,
		},
		{
			name:    "server cert violates its intermediate's name constraint",
			server:  mustServer(t, constraintViolation),
			client:  mustClient(t, clientB, "grpc.node-b.saga"),
			wantErr: true,
		},
		{
			name:    "client cert violates its intermediate's name constraint",
			server:  mustServer(t, serverA),
			client:  mustClient(t, constraintViolation, "grpc.node-a.saga"),
			wantErr: true,
		},
		{
			name:    "revoked peer",
			server:  mustServer(t, serverA, WithRevocation(revokeAll{})),
			client:  mustClient(t, clientB, "grpc.node-a.saga"),
			wantErr: true,
		},
		{
			name:    "service not allowed",
			server:  mustServer(t, serverA, WithPeerCheck(RequireService("backup"))),
			client:  mustClient(t, clientB, "grpc.node-a.saga"),
			wantErr: true,
		},
		{
			name:   "service allowed",
			server: mustServer(t, serverA, WithPeerCheck(RequireService("backup"))),
			client: mustClient(t, backupB, "grpc.node-a.saga"),
		},
		{
			name:   "client side peer check accepts the server",
			server: mustServer(t, serverA),
			client: mustClient(t, clientB, "grpc.node-a.saga", WithPeerCheck(RequireService("grpc"))),
		},
		{
			name:    "client side revocation rejects the server",
			server:  mustServer(t, serverA),
			client:  mustClient(t, clientB, "grpc.node-a.saga", WithRevocation(revokeAll{})),
			wantErr: true,
		},
		{
			name:   "TLS 1.2 client refused",
			server: mustServer(t, serverA),
			client: func() *tls.Config {
				c := mustClient(t, clientB, "grpc.node-a.saga")
				c.MinVersion, c.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
				return c
			}(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			serverErr, clientErr, peer := handshake(t, tt.server, tt.client)
			failed := serverErr != nil || clientErr != nil
			t.Logf("server: %v | client: %v", serverErr, clientErr)
			if failed != tt.wantErr {
				t.Fatalf("server err = %v, client err = %v, want failure = %v", serverErr, clientErr, tt.wantErr)
			}
			if !tt.wantErr {
				node, svc, err := PeerNodeID(peer)
				if err != nil || node != "node-b" {
					t.Fatalf("server sees peer %s/%s, err %v; want node-b", node, svc, err)
				}
			}
		})
	}
}

func TestConfigErrors(t *testing.T) {
	t.Parallel()
	root := newRoot(t)
	ca := newIntermediate(t, root, "node-a")
	f := service(t, root, ca, "node-a", "grpc")
	missing := f.root + ".missing"
	notPEM := f.root + ".bad"
	writeFile(t, notPEM, []byte("not a certificate"))

	tests := []struct {
		name string
		call func() error
	}{
		{"missing root", func() error { _, err := ServerConfig(f.chain, f.key, missing); return err }},
		{"root without certificate", func() error { _, err := ServerConfig(f.chain, f.key, notPEM); return err }},
		{"missing key", func() error { _, err := ServerConfig(f.chain, missing, f.root); return err }},
		{"key does not match chain", func() error { _, err := ServerConfig(f.chain, notPEM, f.root); return err }},
		{"empty server name", func() error { _, err := ClientConfig(f.chain, f.key, f.root, ""); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.call() == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestConfigShape(t *testing.T) {
	t.Parallel()
	root := newRoot(t)
	ca := newIntermediate(t, root, "node-a")
	f := service(t, root, ca, "node-a", "grpc")
	s := mustServer(t, f)
	if s.MinVersion != tls.VersionTLS13 || s.ClientAuth != tls.RequireAndVerifyClientCert || s.ClientCAs == nil {
		t.Fatalf("server config: min %x, client auth %v", s.MinVersion, s.ClientAuth)
	}
	c := mustClient(t, f, "grpc.node-b.saga")
	if c.MinVersion != tls.VersionTLS13 || c.RootCAs == nil || c.ServerName != "grpc.node-b.saga" || c.InsecureSkipVerify {
		t.Fatalf("client config: min %x, server name %q", c.MinVersion, c.ServerName)
	}
}

func TestHotReload(t *testing.T) {
	t.Parallel()
	root := newRoot(t)
	caA := newIntermediate(t, root, "node-a")
	caB := newIntermediate(t, root, "node-b")
	dir := t.TempDir()
	first, firstKey := newLeaf(t, caA, leafSpec{node: "node-a", service: "grpc"})
	f := writeService(t, dir, root, first, firstKey, caA)
	server := mustServer(t, f)
	client := mustClient(t, service(t, root, caB, "node-b", "grpc"), "grpc.node-a.saga")

	served := func() *x509.Certificate {
		t.Helper()
		cert, err := server.GetCertificate(&tls.ClientHelloInfo{})
		if err != nil {
			t.Fatal(err)
		}
		return cert.Leaf
	}
	if !served().Equal(first) {
		t.Fatal("first certificate not served")
	}

	// Renewal rewrites both files; a later mtime triggers the reload.
	second, secondKey := newLeaf(t, caA, leafSpec{node: "node-a", service: "grpc"})
	writeService(t, dir, root, second, secondKey, caA)
	later := time.Now().Add(time.Minute)
	for _, p := range []string{f.chain, f.key} {
		if err := os.Chtimes(p, later, later); err != nil {
			t.Fatal(err)
		}
	}
	if !served().Equal(second) {
		t.Fatal("renewed certificate not picked up")
	}
	if serverErr, clientErr, _ := handshake(t, server, client); serverErr != nil || clientErr != nil {
		t.Fatalf("handshake after reload: server %v, client %v", serverErr, clientErr)
	}

	// A broken rewrite keeps the last good pair.
	writeFile(t, f.key, []byte("garbage"))
	afterBreak := later.Add(time.Minute)
	if err := os.Chtimes(f.key, afterBreak, afterBreak); err != nil {
		t.Fatal(err)
	}
	if !served().Equal(second) {
		t.Fatal("broken key file replaced the served certificate")
	}
	if err := os.Remove(f.chain); err != nil {
		t.Fatal(err)
	}
	if !served().Equal(second) {
		t.Fatal("missing chain file replaced the served certificate")
	}
}

func TestPeerNodeID(t *testing.T) {
	t.Parallel()
	root := newRoot(t)
	ca := newIntermediate(t, root, "node-a")
	leaf := func(s leafSpec) *x509.Certificate {
		c, _ := newLeaf(t, ca, s)
		return c
	}

	tests := []struct {
		name        string
		cert        *x509.Certificate
		wantNode    string
		wantService string
		wantErr     bool
	}{
		{name: "valid", cert: leaf(leafSpec{node: "node-a", service: "backup"}), wantNode: "node-a", wantService: "backup"},
		{name: "nil certificate", cert: nil, wantErr: true},
		{name: "no URI SAN", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{}}), wantErr: true},
		{name: "non-SPIFFE URI only", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"https://saga/node-a/grpc"}}), wantErr: true},
		{name: "other trust domain", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://evil/node-a/grpc"}}), wantErr: true},
		{name: "missing service", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://saga/node-a"}}), wantErr: true},
		{name: "extra path segment", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://saga/node-a/grpc/x"}}), wantErr: true},
		{name: "bad node id", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://saga/Node_A/grpc"}}), wantErr: true},
		{name: "two SPIFFE URIs", cert: leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://saga/node-a/grpc", "spiffe://saga/node-a/pd"}}), wantErr: true},
		{
			name:    "URI claims another node than the DNS SAN",
			cert:    leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://saga/node-b/grpc"}}),
			wantErr: true,
		},
		{
			name:    "URI claims another service than the DNS SAN",
			cert:    leaf(leafSpec{node: "node-a", service: "grpc", uris: []string{"spiffe://saga/node-a/backup"}}),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			node, svc, err := PeerNodeID(tt.cert)
			if tt.wantErr {
				if !errors.Is(err, ErrPeerIdentity) {
					t.Fatalf("err = %v, want ErrPeerIdentity", err)
				}
				return
			}
			if err != nil || node != tt.wantNode || svc != tt.wantService {
				t.Fatalf("got %s/%s, %v; want %s/%s", node, svc, err, tt.wantNode, tt.wantService)
			}
		})
	}
}

func TestRequireService(t *testing.T) {
	t.Parallel()
	root := newRoot(t)
	ca := newIntermediate(t, root, "node-a")
	grpcLeaf, _ := newLeaf(t, ca, leafSpec{node: "node-a", service: "grpc"})
	noID, _ := newLeaf(t, ca, leafSpec{node: "node-a", service: "grpc", uris: []string{}})

	tests := []struct {
		name    string
		check   PeerCheck
		cert    *x509.Certificate
		wantErr error
	}{
		{"allowed", RequireService("grpc"), grpcLeaf, nil},
		{"one of several", RequireService("backup", "grpc"), grpcLeaf, nil},
		{"not allowed", RequireService("backup"), grpcLeaf, ErrServiceNotAllowed},
		{"no identity", RequireService("grpc"), noID, ErrPeerIdentity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.check(tt.cert)
			if tt.wantErr == nil && err != nil || tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err != nil && tt.wantErr == ErrServiceNotAllowed && !strings.Contains(err.Error(), "node-a/grpc") {
				t.Fatalf("error %q does not name the peer", err)
			}
		})
	}
}
