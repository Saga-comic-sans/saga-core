// Command node is a hospital's backend. For now it only connects to its
// Postgres and local NATS leaf and reports their health.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/log"
	"github.com/hikiuzrx/saga/pkg/json"
)

func main() {
	// Distroless has no curl/wget: `node healthcheck` is the container probe.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probe("http://127.0.0.1" + addrPort(os.Getenv("HTTP_ADDR"), ":8080") + "/healthz"))
	}

	cfg, err := config.LoadNode()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	logger := log.New("node", cfg.LogLevel).With("hospital_id", cfg.HospitalID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// pgxpool connects lazily, so the node starts even if Postgres is not up yet.
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("postgres pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Keep retrying forever: the local leaf may start after us.
	nc, err := nats.Connect(cfg.NATSURL,
		nats.Name("saga-node-"+cfg.HospitalID),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(time.Second),
		nats.ConnectHandler(func(*nats.Conn) { logger.Info("nats connected") }),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) { logger.Warn("nats disconnected", "err", err) }),
		nats.ReconnectHandler(func(*nats.Conn) { logger.Info("nats reconnected") }),
	)
	if err != nil {
		logger.Error("nats connect", "err", err)
		os.Exit(1)
	}
	defer nc.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		hctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		dbStatus := "ok"
		if err := pool.Ping(hctx); err != nil {
			dbStatus = err.Error()
		}
		natsStatus := "ok"
		if !nc.IsConnected() {
			natsStatus = nc.Status().String()
		}

		code := http.StatusOK
		if dbStatus != "ok" || natsStatus != "ok" {
			code = http.StatusServiceUnavailable
		}
		json.Write(w, code, map[string]string{
			"hospital_id": cfg.HospitalID,
			"db":          dbStatus,
			"nats":        natsStatus,
		})
	})

	serve(ctx, logger, cfg.HTTPAddr, mux)
}

// serve runs srv until ctx is cancelled, then shuts down gracefully.
func serve(ctx context.Context, logger *slog.Logger, addr string, h http.Handler) {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	logger.Info("http listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server", "err", err)
		os.Exit(1)
	}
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
