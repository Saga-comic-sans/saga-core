package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hikiuzrx/saga/internal/pd/raftnode"
	"github.com/hikiuzrx/saga/internal/pd/server"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/log"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probe("http://127.0.0.1" + addrPort(os.Getenv("HTTP_ADDR"), ":7080") + "/healthz"))
	}

	cfg, err := config.LoadPD()
	if err != nil {
		log.New("pd", "info").Error("config", "err", err)
		os.Exit(1)
	}
	logger := log.New("pd", cfg.LogLevel).With("node_id", cfg.NodeID)

	if len(os.Args) > 1 && os.Args[1] == "recover" {
		rep, err := raftnode.ForceSoleVoter(context.Background(), raftnode.Config{
			NodeID: cfg.NodeID, DataDir: cfg.DataDir, TickInterval: cfg.Tick, HeartbeatTick: cfg.HeartbeatTick,
			ElectionTick: cfg.ElectionTick, SnapshotCount: uint64(cfg.SnapshotCount), Logger: logger,
		})
		if err != nil {
			logger.Error("pd recover", "err", err)
			os.Exit(1)
		}
		logger.Info("pd recovered as the only voter; start it normally, then rejoin the other members as learners",
			"index", rep.Index, "term", rep.Term, "old_voters", rep.OldVoters, "wal_backup", rep.WALBackup)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := server.New(server.FromConfig(cfg, logger))
	if err != nil {
		logger.Error("pd", "err", err)
		os.Exit(1)
	}
	if err := srv.Start(ctx); err != nil {
		logger.Error("pd start", "err", err)
		os.Exit(1)
	}
	<-srv.Done()
	logger.Info("pd stopped")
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

func addrPort(addr, def string) string {
	if addr == "" {
		addr = def
	}
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[i:]
		}
	}
	return def
}
