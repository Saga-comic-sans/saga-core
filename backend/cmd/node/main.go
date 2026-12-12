package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/tmc/langchaingo/llms/openai"

	"github.com/hikiuzrx/saga/internal/node/api"
	analyticsapi "github.com/hikiuzrx/saga/internal/node/api/analytics"
	assistantapi "github.com/hikiuzrx/saga/internal/node/api/assistant"
	backupsapi "github.com/hikiuzrx/saga/internal/node/api/backups"
	eventsapi "github.com/hikiuzrx/saga/internal/node/api/events"
	federatedapi "github.com/hikiuzrx/saga/internal/node/api/federated"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	notificationsapi "github.com/hikiuzrx/saga/internal/node/api/notifications"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	recordsapi "github.com/hikiuzrx/saga/internal/node/api/records"
	resourcesapi "github.com/hikiuzrx/saga/internal/node/api/resources"
	searchapi "github.com/hikiuzrx/saga/internal/node/api/search"
	surveillanceapi "github.com/hikiuzrx/saga/internal/node/api/surveillance"
	workflowsapi "github.com/hikiuzrx/saga/internal/node/api/workflows"
	"github.com/hikiuzrx/saga/internal/node/backupstatus"
	"github.com/hikiuzrx/saga/internal/node/cluster"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/analytics"
	"github.com/hikiuzrx/saga/internal/node/domain/assistant"
	"github.com/hikiuzrx/saga/internal/node/domain/backups"
	"github.com/hikiuzrx/saga/internal/node/domain/federated"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/internal/node/domain/notifications"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/internal/node/domain/search"
	"github.com/hikiuzrx/saga/internal/node/domain/surveillance"
	"github.com/hikiuzrx/saga/internal/node/natsio"
	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/internal/node/seed"
	"github.com/hikiuzrx/saga/internal/node/store"
	"github.com/hikiuzrx/saga/internal/node/trainer"
	"github.com/hikiuzrx/saga/internal/node/workflow"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/ids"
	"github.com/hikiuzrx/saga/internal/platform/log"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/pkg/json"
)

func main() {

	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probe("http://127.0.0.1" + addrPort(os.Getenv("HTTP_ADDR"), ":8080") + "/healthz"))
	}

	cfg, err := config.LoadNode()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	logger := log.New("node", cfg.LogLevel).With("node_id", cfg.NodeID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("postgres pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	db := store.New(pool, ids.UUIDv7{})
	if err := retry(ctx, logger, "peers", func() error { return initPeers(ctx, db, cfg) }); err != nil {
		logger.Error("peers", "err", err)
		os.Exit(1)
	}
	seedEnv := seed.Env{Demo: cfg.Demo, Clock: domain.SystemClock{}, IDs: ids.UUIDv7{}, Node: cfg.NodeID}
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		if err := seed.Run(ctx, db, seedEnv); err != nil {
			logger.Error("seed", "err", err)
			os.Exit(1)
		}
		logger.Info("seeded demo data")
		return
	}

	kick := make(chan struct{}, 1)
	watcher := newWatcher(cfg, logger, kick)
	if err := watcher.LoadCache(); err != nil {
		logger.Warn("cluster cache unreadable, waiting for pd", "err", err)
	}
	revocation := mtls.WithRevocation(watcher)

	tlsFiles := natsio.TLSFiles{Cert: cfg.TLSCertFile, Key: cfg.TLSKeyFile, Root: cfg.TLSRootFile}
	nc, err := natsio.Connect(cfg.NATSURL, natsio.ServerName(cfg.NodeID), tlsFiles, "saga-"+cfg.NodeID, logger, revocation)
	if err != nil {
		logger.Error("nats connect", "err", err)
		os.Exit(1)
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		logger.Error("jetstream", "err", err)
		os.Exit(1)
	}
	natsio.MaxAge = cfg.StreamMaxAge
	var background sync.WaitGroup
	background.Go(func() { natsio.SetupUntilDone(ctx, js, cfg.NodeID, nil, logger) })
	retention := &natsio.Retention{JS: js, Self: cfg.NodeID, MaxAge: cfg.StreamMaxAge, Mark: db.MarkSendsExpired, Logger: logger, Now: time.Now}
	background.Go(func() { retention.Run(ctx, cfg.RetentionChk) })

	clock := domain.SystemClock{}
	hlcClock, err := outbox.SeedClock(ctx, pool, time.Now)
	if err != nil {
		logger.Error("hlc seed", "err", err)
		os.Exit(1)
	}
	emitter := outbox.NewEmitter(cfg.NodeID, hlcClock, ids.UUIDv7{}, time.Now, outbox.DefaultRegistry)

	relay := outbox.NewRelay(pool, natsio.Publisher{JS: js}, logger, outbox.RelayConfig{Origin: cfg.NodeID})
	background.Go(func() {
		if err := relay.Run(ctx); err != nil {
			logger.Error("relay stopped", "err", err)
		}
	})
	listener := store.NewListener(pool, logger)
	go listener.Run(ctx)
	notifySvc := notifications.NewService(db, db, db, db, clock, ids.UUIDv7{})
	resSvc := resources.NewService(resources.Deps{
		Tx: db, Repo: db, Audit: db, Outbox: db, Publish: db, Notifier: notifySvc, Clock: clock, IDs: ids.UUIDv7{},
	})
	patSvc := patients.NewService(db, db, db, clock, ids.UUIDv7{}, store.Files{Dir: cfg.FilesDir, IDs: ids.UUIDv7{}}, notifySvc)
	wfSvc := workflow.NewService(workflow.Deps{
		Tx: db, Repo: db, Audit: db, Events: store.NewEvents(emitter), Publish: db, Notifier: notifySvc, Clock: clock,
		IDs:   ids.UUIDv7{},
		Steps: workflow.ServiceSteps{Resources: resSvc, Patients: patSvc, Lookup: db, Notifier: notifySvc, Clock: clock},
	})
	flRunner := trainer.New(trainer.Config{
		Host: cfg.FLDockerHost, Image: cfg.FLTrainerImage, Volume: cfg.FLJobsVolume, JobsDir: cfg.FLJobsDir,
		Node: cfg.NodeID, Timeout: cfg.FLTrainerTimeout,
	}, logger)
	flSvc := federated.NewService(federated.Deps{
		Tx: db, Repo: db.FederatedRepo(), Audit: db, Events: store.NewEvents(emitter), Publish: db, Notifier: notifySvc,
		Clock: clock, IDs: ids.UUIDv7{}, Trainer: flRunner, Logger: logger.With("component", "federated"),
		Config: federated.Config{Node: cfg.NodeID},
	})
	handlers := natsio.Handlers{outbox.TypePing: natsio.PingHandler(logger)}
	for _, typ := range workflow.EventTypes {
		handlers[typ] = func(ctx context.Context, tx pgx.Tx, e outbox.Event) error {
			return wfSvc.Apply(ctx, tx, e.Origin, e.Type, e.Data)
		}
	}
	for _, typ := range federated.EventTypes {
		handlers[typ] = func(ctx context.Context, tx pgx.Tx, e outbox.Event) error {
			return flSvc.Apply(ctx, tx, e.Origin, e.Type, e.Data)
		}
	}
	links := natsio.NewLinks(ctx, natsio.ConsumerConfig{
		Self: cfg.NodeID, TLS: tlsFiles, DB: pool, Clock: hlcClock, Handlers: handlers,
		DeadLetters: natsio.PgDeadLetters{DB: pool}, Logger: logger, Revocation: watcher,
	})
	rcfg := cluster.ReconcilerConfig{
		Self: cfg.NodeID, Consumers: natsio.JSConsumers{JS: js, Self: cfg.NodeID}, Links: links, Logger: logger,
	}
	if !cfg.StaticPeers {
		rcfg.Peers = db
	}
	if cfg.NATSUsers != "" {
		rcfg.Users = natsio.UsersFile{Path: cfg.NATSUsers, Self: cfg.NodeID}
	}
	reconciler := cluster.NewReconciler(rcfg)
	if !cfg.StaticPeers {
		background.Go(func() { watcher.Run(ctx) })
	}
	background.Go(func() { reconciler.Run(ctx, watcher, kick, cfg.Reconcile) })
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
		Demo:         cfg.Demo,
		Reseed:       func(ctx context.Context) error { return seed.Run(ctx, db, seedEnv) },
		DevEndpoints: cfg.DevEndpoints,
		Events:       store.NewEvents(emitter),
	})
	asstSvc, err := assistantService(cfg, db, clock, logger)
	if err != nil {
		logger.Error("assistant", "err", err)
		os.Exit(1)
	}

	survSvc := surveillance.NewService(db, db, db, clock, ids.UUIDv7{}, surveillance.LocalOnly{})
	searchSvc := search.NewService(db, db.SearchRepo(), db, clock, ids.UUIDv7{})
	analyticsSvc := analytics.NewService(db.AnalyticsRepo(), clock)
	bstatus := backupstatus.New(cfg.NodeID)
	server := &api.Server{
		Assistant: assistantapi.New(asstSvc),
		Identity:  identityapi.New(idSvc, clock), Platform: platformapi.New(platSvc, clock, health),
		Patients: patientsapi.New(patSvc), Records: recordsapi.New(patSvc),
		Resources: resourcesapi.New(resSvc), Notifications: notificationsapi.New(notifySvc),
		Events:  eventsapi.New(listener, 0),
		Palette: searchapi.New(searchSvc), Analytics: analyticsapi.New(analyticsSvc, platSvc),
		Surveillance: surveillanceapi.New(survSvc), Workflows: workflowsapi.New(wfSvc),
		Federated: federatedapi.New(flSvc),
		Backups:   backupsapi.New(backups.NewService(backups.Deps{Node: cfg.NodeID, Mesh: bstatus, Agent: bstatus, Database: db})),
	}
	go scanLoop(ctx, logger, survSvc, cfg.SurveillanceInterval)
	go deadlineLoop(ctx, logger, wfSvc)
	go flLoop(ctx, logger, flRunner, flSvc, cfg.FLInterval)

	mux := http.NewServeMux()
	mux.Handle(api.BasePath+"/", api.Handler(server, idSvc, db, logger))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		hctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		dbStatus := "ok"
		if err := pool.Ping(hctx); err != nil {
			dbStatus = err.Error()
		}
		var outboxStatus any
		if st, err := outbox.ReadStats(hctx, pool, time.Now()); err != nil {
			outboxStatus = map[string]string{"error": "unavailable"}
		} else {
			outboxStatus = st
		}

		natsStatus := natsio.ReadStatus(hctx, nc, js, cfg.NodeID, links.Consumers())

		code, status := http.StatusOK, "ok"
		if dbStatus != "ok" || !natsStatus.OK() {
			code, status = http.StatusServiceUnavailable, "degraded"
		}
		json.Write(w, code, map[string]any{
			"status":    status,
			"node_id":   cfg.NodeID,
			"db":        dbStatus,
			"nats":      natsStatus,
			"outbox":    outboxStatus,
			"cluster":   watcher.State(),
			"retention": retention.Status(),
		})
	})

	serve(ctx, logger, cfg.HTTPAddr, mux)
	background.Go(links.Wait)
	waitFor(&background, 20*time.Second, logger)
}

func waitFor(wg *sync.WaitGroup, limit time.Duration, logger *slog.Logger) {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
		logger.Warn("shutdown: background work still running after", "limit", limit)
	}
}

func initPeers(ctx context.Context, db *store.Store, cfg config.Node) error {
	if cfg.StaticPeers {
		return db.SyncPeers(ctx, cfg.NodeID, cfg.Peers, time.Now())
	}
	return db.EnsureSelfPeer(ctx, cfg.NodeID, time.Now())
}

func newWatcher(cfg config.Node, logger *slog.Logger, kick chan struct{}) *cluster.Watcher {
	if cfg.StaticPeers {
		s := cluster.Snapshot{Revoked: map[string]string{}}
		for _, p := range cfg.Peers {
			s.Members = append(s.Members, cluster.Member{NodeID: p.NodeID, GRPCAddr: p.GRPCAddr, NATSURL: p.NATSURL, Status: cluster.StatusApproved})
		}
		logger.Warn("PEERS_STATIC=true: membership from PEERS, not PD (dev and tests only)", "peers", len(cfg.Peers))
		return cluster.NewStatic(s)
	}
	return cluster.NewWatcher(cluster.WatcherConfig{
		Self: cfg.NodeID, PDAddr: cfg.PDAddr, CachePath: cfg.ClusterCache, Logger: logger,
		TLS: cluster.TLSFiles{Cert: cfg.TLSCertFile, Key: cfg.TLSKeyFile, Root: cfg.TLSRootFile},
		OnChange: func(cluster.Snapshot) {
			select {
			case kick <- struct{}{}:
			default:
			}
		},
	})
}

func retry(ctx context.Context, logger *slog.Logger, what string, fn func() error) error {
	var err error
	for attempt := 1; attempt <= 30; attempt++ {
		if err = fn(); err == nil {
			return nil
		}
		logger.Warn(what+" failed, retrying", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return err
}

// scanLoop runs the outbreak detector now and then every interval until ctx
// is cancelled. A failed scan (database not up yet, no seed) is logged and
// retried at the next tick. An interval of 0 or less turns the timer off.
func scanLoop(ctx context.Context, logger *slog.Logger, svc *surveillance.Service, every time.Duration) {
	if every <= 0 {
		logger.Info("outbreak scan timer off")
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		res, err := svc.Scan(ctx)
		switch {
		case err != nil:
			logger.Warn("outbreak scan", "err", err)
		case res.Opened+res.Updated+res.Resolved > 0:
			logger.Info("outbreak scan", "opened", res.Opened, "updated", res.Updated, "resolved", res.Resolved)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// deadlineLoop expires or escalates workflow runs past their deadline every
// 30 seconds until ctx is cancelled.
func deadlineLoop(ctx context.Context, logger *slog.Logger, svc *workflow.Service) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if n, err := svc.CloseOverdue(ctx); err != nil {
			logger.Warn("run deadlines", "err", err)
		} else if n > 0 {
			logger.Info("run deadlines", "closed", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// assistantService wires the assistant module. Without GRID_API_KEY the
// assistant has no language model and answers that it is off.
func assistantService(cfg config.Node, db *store.Store, clock domain.Clock, logger *slog.Logger) (*assistant.Service, error) {
	var agent *assistant.Agent
	if cfg.GridAPIKey != "" {
		model, err := openai.New(
			openai.WithToken(cfg.GridAPIKey),
			openai.WithBaseURL(cfg.GridBaseURL),
			openai.WithModel(cfg.GridModel),
		)
		if err != nil {
			return nil, fmt.Errorf("grid model: %w", err)
		}
		if agent, err = assistant.NewAgent(model, func() string { return ids.UUIDv7{}.New().String() }); err != nil {
			return nil, err
		}
		logger.Info("assistant model", "base_url", cfg.GridBaseURL, "model", cfg.GridModel)
	} else {
		logger.Warn("assistant model off: GRID_API_KEY is not set")
	}
	return assistant.NewService(db, db, db, clock, ids.UUIDv7{}, agent, assistant.Config{Timeout: cfg.AssistantTimeout}), nil
}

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

// flLoop removes trainer containers left by a previous process, then runs the
// federated learning engine every interval until ctx is cancelled. A failed
// tick is logged and retried at the next one.
func flLoop(ctx context.Context, logger *slog.Logger, runner *trainer.Docker, svc *federated.Service, every time.Duration) {
	if err := runner.Cleanup(ctx); err != nil && !errors.Is(err, federated.ErrTrainerUnavailable) {
		logger.Warn("federated: trainer cleanup", "err", err)
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := svc.Tick(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("federated tick", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
