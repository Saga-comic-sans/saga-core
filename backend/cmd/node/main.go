// Command node is a hospital's backend: the HTTP API on /api/v1 and /healthz.
// `node seed` fills the database with the demo data (SAGA_DEMO=1 only).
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

	"github.com/hikiuzrx/saga/internal/node/api"
	analyticsapi "github.com/hikiuzrx/saga/internal/node/api/analytics"
	eventsapi "github.com/hikiuzrx/saga/internal/node/api/events"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	notificationsapi "github.com/hikiuzrx/saga/internal/node/api/notifications"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	recordsapi "github.com/hikiuzrx/saga/internal/node/api/records"
	resourcesapi "github.com/hikiuzrx/saga/internal/node/api/resources"
	searchapi "github.com/hikiuzrx/saga/internal/node/api/search"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/analytics"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/internal/node/domain/notifications"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/internal/node/domain/search"
	"github.com/hikiuzrx/saga/internal/node/seed"
	"github.com/hikiuzrx/saga/internal/node/store"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/ids"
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

	db := store.New(pool, ids.UUIDv7{})
	seedEnv := seed.Env{Demo: cfg.Demo, Clock: domain.SystemClock{}, IDs: ids.UUIDv7{}, Hospital: cfg.HospitalID}
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		if err := seed.Run(ctx, db, seedEnv); err != nil {
			logger.Error("seed", "err", err)
			os.Exit(1)
		}
		logger.Info("seeded demo data")
		return
	}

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

	clock := domain.SystemClock{}
	health := func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		if !nc.IsConnected() {
			return errors.New("nats: " + nc.Status().String())
		}
		return nil
	}
	idSvc := identity.NewService(db, db, db, clock, ids.UUIDv7{}, identity.Config{SessionTTL: cfg.SessionTTL, Demo: cfg.Demo})
	platSvc := platform.NewService(db, db, db, clock, platform.Config{
		Demo:   cfg.Demo,
		Reseed: func(ctx context.Context) error { return seed.Run(ctx, db, seedEnv) },
	})
	// One LISTEN connection feeds every open event stream; it stops with ctx.
	listener := store.NewListener(pool, logger)
	go listener.Run(ctx)
	notifySvc := notifications.NewService(db, db, db, db, clock, ids.UUIDv7{})
	resSvc := resources.NewService(resources.Deps{
		Tx: db, Repo: db, Audit: db, Outbox: db, Publish: db, Notifier: notifySvc, Clock: clock, IDs: ids.UUIDv7{},
	})
	patSvc := patients.NewService(db, db, db, clock, ids.UUIDv7{}, store.Files{Dir: cfg.FilesDir, IDs: ids.UUIDv7{}}, notifySvc)
	searchSvc := search.NewService(db, db.SearchRepo(), db, clock, ids.UUIDv7{})
	analyticsSvc := analytics.NewService(db.AnalyticsRepo(), clock)
	server := &api.Server{
		Identity: identityapi.New(idSvc, clock), Platform: platformapi.New(platSvc, clock, health),
		Patients: patientsapi.New(patSvc), Records: recordsapi.New(patSvc),
		Resources: resourcesapi.New(resSvc), Notifications: notificationsapi.New(notifySvc),
		Events:  eventsapi.New(listener, 0),
		Palette: searchapi.New(searchSvc), Analytics: analyticsapi.New(analyticsSvc, platSvc),
	}

	mux := http.NewServeMux()
	mux.Handle(api.BasePath+"/", api.Handler(server, idSvc, logger))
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

		code, status := http.StatusOK, "ok"
		if dbStatus != "ok" || natsStatus != "ok" {
			code, status = http.StatusServiceUnavailable, "degraded"
		}
		json.Write(w, code, map[string]string{
			"status":      status,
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
