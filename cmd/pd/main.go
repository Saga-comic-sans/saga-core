// Command pd is a hospital's placement-driver (cluster metadata) service.
// For now it only reports health and that its data directory is writable;
// the Raft node (go.etcd.io/raft/v3) comes in a later task.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/hikiuzrx/saga/internal/platform/log"
	"github.com/hikiuzrx/saga/pkg/env"
	"github.com/hikiuzrx/saga/pkg/json"
)

func main() {
	// Distroless has no curl/wget: `pd healthcheck` is the container probe.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probe("http://127.0.0.1" + addrPort(os.Getenv("HTTP_ADDR"), ":7080") + "/healthz"))
	}

	var r env.Reader
	cfg := struct{ ID, DataDir, HTTPAddr, LogLevel string }{
		ID:       r.Required("PD_ID"),
		DataDir:  r.Required("PD_DATA_DIR"), // reserved for the Raft WAL + snapshots
		HTTPAddr: r.String("HTTP_ADDR", ":7080"),
		LogLevel: r.String("LOG_LEVEL", "info"),
	}
	if err := r.Err(); err != nil {
		log.New("pd", "info").Error("config", "err", err)
		os.Exit(1)
	}
	logger := log.New("pd", cfg.LogLevel).With("pd_id", cfg.ID)

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		logger.Error("data dir", "dir", cfg.DataDir, "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		dataStatus := "ok"
		if err := checkWritable(cfg.DataDir); err != nil {
			dataStatus = err.Error()
		}
		code := http.StatusOK
		if dataStatus != "ok" {
			code = http.StatusServiceUnavailable
		}
		json.Write(w, code, map[string]string{
			"pd_id":    cfg.ID,
			"data_dir": dataStatus,
		})
	})

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	logger.Info("http listening", "addr", cfg.HTTPAddr, "data_dir", cfg.DataDir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server", "err", err)
		os.Exit(1)
	}
}

// checkWritable creates and removes a probe file in dir.
func checkWritable(dir string) error {
	p := filepath.Join(dir, ".healthz")
	if err := os.WriteFile(p, []byte("ok"), 0o600); err != nil {
		return err
	}
	return os.Remove(p)
}

// probe GETs url and returns a process exit code (0 healthy, 1 not).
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

// addrPort returns the ":port" suffix of addr (or def when addr is empty).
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
