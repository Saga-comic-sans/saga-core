package backup

import (
	"fmt"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

type TLSFiles struct{ Cert, Key, Root string }

type GRPCDialer struct {
	TLS     TLSFiles
	Addr    func(node string) string
	Revoked mtls.RevocationChecker

	mu    sync.Mutex
	conns map[string]*dialed
}

type dialed struct {
	addr string
	conn *grpc.ClientConn
}

func (d *GRPCDialer) Client(node string) (backupv1.BackupServiceClient, error) {
	addr := d.Addr(node)
	if addr == "" {
		return nil, fmt.Errorf("no backup address for %s", node)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conns == nil {
		d.conns = map[string]*dialed{}
	}
	if c, ok := d.conns[node]; ok && c.addr == addr {
		return backupv1.NewBackupServiceClient(c.conn), nil
	} else if ok {
		c.conn.Close()
	}
	opts := []mtls.Option{mtls.WithPeerCheck(mtls.RequireService("backup"))}
	if d.Revoked != nil {
		opts = append(opts, mtls.WithRevocation(d.Revoked))
	}
	cfg, err := mtls.ClientConfig(d.TLS.Cert, d.TLS.Key, d.TLS.Root, "backup."+node+".saga", opts...)
	if err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		return nil, err
	}
	d.conns[node] = &dialed{addr: addr, conn: conn}
	return backupv1.NewBackupServiceClient(conn), nil
}

func (d *GRPCDialer) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.conns {
		c.conn.Close()
	}
	d.conns = nil
}

func ServerCredentials(files TLSFiles, revoked mtls.RevocationChecker) (credentials.TransportCredentials, error) {
	opts := []mtls.Option{mtls.WithPeerCheck(mtls.RequireService("backup"))}
	if revoked != nil {
		opts = append(opts, mtls.WithRevocation(revoked))
	}
	cfg, err := mtls.ServerConfig(files.Cert, files.Key, files.Root, opts...)
	if err != nil {
		return nil, err
	}
	return credentials.NewTLS(cfg), nil
}
