package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/backup"
	"github.com/hikiuzrx/saga/internal/node/cluster"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/log"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/internal/platform/sigs"
	"github.com/hikiuzrx/saga/pkg/json"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: saga-backup push <path> <name> | run | healthcheck")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "push":
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: saga-backup push <path> <wal file name>")
			os.Exit(2)
		}
		if err := (backup.Queue{Root: config.BackupDir()}).Push(os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, "saga-backup push:", err)
			os.Exit(1)
		}
	case "healthcheck":
		os.Exit(probe("http://127.0.0.1" + port(os.Getenv("HTTP_ADDR"), ":9080") + "/healthz"))
	case "run":
		if err := run(); err != nil {
			fmt.Fprintln(os.Stderr, "saga-backup:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown command", os.Args[1])
		os.Exit(2)
	}
}

func run() error {
	cfg, err := config.LoadBackup()
	if err != nil {
		return err
	}
	logger := log.New("backup", cfg.LogLevel).With("node_id", cfg.NodeID)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	files := backup.TLSFiles{Cert: cfg.TLSCertFile, Key: cfg.TLSKeyFile, Root: cfg.TLSRootFile}
	signer, err := sigs.NewSigner(files.Cert, files.Key)
	if err != nil {
		return err
	}
	if signer.Node() != cfg.NodeID {
		return fmt.Errorf("the backup certificate is for %s, not %s", signer.Node(), cfg.NodeID)
	}
	recipient, err := backup.ParseRecipientFile(cfg.AgeRecipient)
	if err != nil {
		return fmt.Errorf("age recipient: %w", err)
	}
	roots, err := mtls.LoadRoots(files.Root)
	if err != nil {
		return err
	}
	queue := backup.Queue{Root: cfg.Dir}
	if err := queue.Init(); err != nil {
		return err
	}

	var agent *backup.Agent
	watcher := cluster.NewWatcher(cluster.WatcherConfig{
		Self: cfg.NodeID, PDAddr: cfg.PDAddr, CachePath: cfg.ClusterCache, Logger: logger,
		TLS: cluster.TLSFiles{Cert: files.Cert, Key: files.Key, Root: files.Root},
		OnChange: func(cluster.Snapshot) {
			if agent != nil {
				agent.Kick()
			}
		},
	})
	if err := watcher.LoadCache(); err != nil {
		logger.Warn("membership cache unreadable", "err", err)
	}
	settings := backup.DefaultSettings()
	settings.DefaultRF, settings.W, settings.KeepBase, settings.DownGrace, settings.Diverse, settings.QuotaBytes =
		cfg.RF, cfg.W, cfg.KeepBase, cfg.DownGrace, cfg.Diverse, cfg.QuotaBytes
	members := backup.NewMembers(watcher.Snapshot, watcher.CheckRevocation, settings)
	storage := &backup.FS{Root: queue.Peers(), Quota: cfg.QuotaBytes}
	server := backup.NewServer(backup.ServerConfig{Self: cfg.NodeID, Storage: storage, Roots: roots, View: members, TmpDir: queue.Peers(), Logger: logger})
	dialer := &backup.GRPCDialer{TLS: files, Addr: members.Addr, Revoked: watcher}
	defer dialer.Close()

	pd, err := pdClient(cfg, files)
	if err != nil {
		return err
	}
	defer pd.conn.Close()
	agent, err = backup.NewAgent(backup.AgentConfig{
		Self: cfg.NodeID, Queue: queue, Storage: storage, Members: members, Dial: dialer, Server: server, Logger: logger,
		Protector: backup.Protector{Recipient: recipient, Signer: signer, Now: time.Now},
		Roots:     roots,
		Report:    pd.report,
	})
	if err != nil {
		return err
	}
	base := &backup.BaseBackuper{
		Queue: queue, DatabaseURL: cfg.DatabaseURL, Host: cfg.PGHost, Port: cfg.PGPort, User: cfg.PGUser, Password: cfg.PGPassword,
		Logger: logger, Now: time.Now,
	}

	creds, err := backup.ServerCredentials(files, watcher)
	if err != nil {
		return err
	}
	gs := grpc.NewServer(grpc.Creds(creds))
	backupv1.RegisterBackupServiceServer(gs, server)
	lis, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	admin, err := adminServer(cfg, files, base, agent, logger)
	if err != nil {
		return err
	}
	status := &http.Server{Addr: cfg.HTTPAddr, Handler: statusMux(cfg, agent, watcher, members), ReadHeaderTimeout: 5 * time.Second}

	var wg sync.WaitGroup
	wg.Go(func() { _ = gs.Serve(lis) })
	wg.Go(func() { _ = status.ListenAndServe() })
	wg.Go(func() { _ = admin.ListenAndServeTLS("", "") })
	wg.Go(func() { watcher.Run(ctx) })
	wg.Go(func() { agent.Run(ctx) })
	wg.Go(func() { pd.refreshSettings(ctx, cfg, members, settings, logger) })
	wg.Go(func() {
		base.Schedule(ctx, cfg.BaseEvery, func() *time.Time { return agent.Health().LastBaseBackupAt })
	})
	logger.Info("backup agent running", "grpc", cfg.Addr, "http", cfg.HTTPAddr, "admin", cfg.AdminAddr)

	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = status.Shutdown(sctx)
	_ = admin.Shutdown(sctx)
	gs.GracefulStop()
	wg.Wait()
	return nil
}

func statusMux(cfg config.Backup, agent *backup.Agent, watcher *cluster.Watcher, members *backup.Members) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		place := members.Placement(cfg.NodeID)
		json.Write(w, http.StatusOK, map[string]any{
			"status": "ok", "node_id": cfg.NodeID, "backup": agent.Health(), "placement": place, "cluster": watcher.State(),
		})
	})
	return mux
}

func adminServer(cfg config.Backup, files backup.TLSFiles, base *backup.BaseBackuper, agent *backup.Agent, logger *slog.Logger) (*http.Server, error) {
	tlsCfg, err := mtls.ServerConfig(files.Cert, files.Key, files.Root, mtls.WithChainCheck(mtls.RequireAdmin()))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /base-backup", func(w http.ResponseWriter, r *http.Request) {
		name, err := base.Take(r.Context())
		if err != nil {
			json.Error(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		admin, _ := mtls.PeerAdmin(r.TLS.VerifiedChains[0])
		logger.Info("base backup requested", "admin", admin, "name", name)
		agent.Kick()
		json.Write(w, http.StatusOK, map[string]string{"name": name})
	})
	return &http.Server{
		Addr: cfg.AdminAddr, Handler: mux, TLSConfig: tlsCfg, ReadHeaderTimeout: 5 * time.Second,
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelDebug),
	}, nil
}

type pdConn struct {
	conn   *grpc.ClientConn
	client pdv1.PDServiceClient
}

func pdClient(cfg config.Backup, files backup.TLSFiles) (*pdConn, error) {
	tlsCfg, err := mtls.ClientConfig(files.Cert, files.Key, files.Root, "pd."+cfg.NodeID+".saga", mtls.WithPeerCheck(mtls.RequireService("pd")))
	if err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient(cfg.PDAddr, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	if err != nil {
		return nil, err
	}
	return &pdConn{conn: conn, client: pdv1.NewPDServiceClient(conn)}, nil
}

func (p *pdConn) report(ctx context.Context, r backup.Report) error {
	var at int64
	if !r.LatestBaseAt.IsZero() {
		at = r.LatestBaseAt.UnixMilli()
	}
	_, err := p.client.ReportBackup(ctx, &pdv1.ReportBackupRequest{
		Owner: r.Owner, Replicas: r.Replicas, LatestBase: r.LatestBase, LatestBaseUnixMs: at, SafeWal: r.SafeWAL,
	})
	return err
}

func (p *pdConn) refreshSettings(ctx context.Context, cfg config.Backup, members *backup.Members, base backup.Settings, logger *slog.Logger) {
	keys := []string{"backup.default_rf", "backup.write_quorum", "backup.keep_base", "backup.down_grace", "backup.diverse"}
	t := time.NewTicker(cfg.ConfigRefresh)
	defer t.Stop()
	for {
		values := map[string]string{}
		var errs []error
		all := append([]string(nil), keys...)
		for _, c := range members.Candidates() {
			all = append(all, "backup.rf."+c.NodeID)
		}
		for _, k := range all {
			gctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			resp, err := p.client.GetConfig(gctx, &pdv1.GetConfigRequest{Key: k, Consistency: pdv1.Consistency_CONSISTENCY_LOCAL})
			cancel()
			if err != nil {
				errs = append(errs, err)
				break
			}
			if resp.GetFound() {
				values[k] = resp.GetValue()
			}
		}
		if len(errs) == 0 {
			next := base.Apply(values)
			if next.W > next.DefaultRF {
				next.W = next.DefaultRF
			}
			members.SetSettings(next)
		} else if ctx.Err() == nil {
			logger.Debug("backup settings from pd unavailable, keeping the current ones", "err", errors.Join(errs...))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func probe(url string) int {
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func port(addr, def string) string {
	if addr == "" {
		addr = def
	}
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[i:]
	}
	return def
}
