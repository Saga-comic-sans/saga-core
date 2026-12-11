package cluster

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

const (
	SourceNone  = "none"
	SourcePD    = "pd"
	SourceCache = "cache"
	SourceFile  = "static"
)

type TLSFiles struct{ Cert, Key, Root string }

type WatcherConfig struct {
	Self      string
	PDAddr    string
	TLS       TLSFiles
	CachePath string
	Logger    *slog.Logger
	Now       func() time.Time
	OnChange  func(Snapshot)
}

type State struct {
	Source       string  `json:"source"`
	AgeSeconds   float64 `json:"age_seconds"`
	AppliedIndex uint64  `json:"applied_index"`
	Members      int     `json:"members"`
	LastError    string  `json:"last_error,omitempty"`
}

type Watcher struct {
	cfg WatcherConfig
	log *slog.Logger

	mu      sync.RWMutex
	snap    Snapshot
	has     bool
	source  string
	lastErr string
}

func NewWatcher(cfg WatcherConfig) *Watcher {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Watcher{cfg: cfg, log: cfg.Logger.With("component", "cluster"), source: SourceNone}
}

func NewStatic(s Snapshot) *Watcher {
	w := NewWatcher(WatcherConfig{})
	w.snap, w.has, w.source = s, true, SourceFile
	return w
}

func (w *Watcher) Snapshot() (Snapshot, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.snap, w.has
}

func (w *Watcher) State() State {
	w.mu.RLock()
	defer w.mu.RUnlock()
	st := State{Source: w.source, AppliedIndex: w.snap.AppliedIndex, Members: len(w.snap.Members), LastError: w.lastErr}
	if w.has && !w.snap.ReceivedAt.IsZero() {
		st.AgeSeconds = w.cfg.Now().Sub(w.snap.ReceivedAt).Seconds()
	}
	return st
}

func (w *Watcher) LoadCache() error {
	s, ok, err := LoadCache(w.cfg.CachePath)
	if err != nil || !ok {
		return err
	}
	w.mu.Lock()
	w.snap, w.has, w.source = s, true, SourceCache
	w.mu.Unlock()
	w.log.Info("cluster: loaded cached membership", "members", len(s.Members), "applied_index", s.AppliedIndex, "received_at", s.ReceivedAt)
	w.changed(s)
	return nil
}

func (w *Watcher) Run(ctx context.Context) {
	wait := 500 * time.Millisecond
	for {
		err := w.watch(ctx)
		if ctx.Err() != nil {
			return
		}
		w.mu.Lock()
		if w.has {
			w.source = SourceCache
		}
		w.lastErr = errString(err)
		w.mu.Unlock()
		w.log.Warn("cluster: pd watch lost, using the cached membership", "err", err, "retry_in", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 10*time.Second)
		if err == nil {
			wait = 500 * time.Millisecond
		}
	}
}

func (w *Watcher) watch(ctx context.Context) error {
	tlsCfg, err := mtls.ClientConfig(w.cfg.TLS.Cert, w.cfg.TLS.Key, w.cfg.TLS.Root, "pd."+w.cfg.Self+".saga",
		mtls.WithPeerCheck(func(c *x509.Certificate) error {
			node, svc, err := mtls.PeerNodeID(c)
			if err != nil {
				return err
			}
			if node != w.cfg.Self || svc != "pd" {
				return fmt.Errorf("%w: %s/%s is not this node's pd", mtls.ErrPeerIdentity, node, svc)
			}
			return nil
		}))
	if err != nil {
		return err
	}
	conn, err := grpc.NewClient(w.cfg.PDAddr, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := pdv1.NewPDServiceClient(conn).Watch(ctx, &pdv1.WatchRequest{})
	if err != nil {
		return err
	}
	for {
		r, err := stream.Recv()
		if err != nil {
			return err
		}
		if !r.GetHasLeader() {
			w.noQuorum(FromProto(r, w.cfg.Now()))
			continue
		}
		w.apply(FromProto(r, w.cfg.Now()))
	}
}

func (w *Watcher) apply(s Snapshot) {
	if w.cfg.CachePath != "" {
		if err := SaveCache(w.cfg.CachePath, s); err != nil {
			w.log.Error("cluster: save membership cache", "err", err)
		}
	}
	w.mu.Lock()
	first := w.source != SourcePD
	w.snap, w.has, w.source, w.lastErr = s, true, SourcePD, ""
	w.mu.Unlock()
	if first {
		w.log.Info("cluster: watching pd", "members", len(s.Members), "applied_index", s.AppliedIndex)
	}
	w.changed(s)
}

func (w *Watcher) noQuorum(s Snapshot) {
	w.mu.Lock()
	had := w.has
	if had {
		if w.source != SourceCache {
			w.log.Warn("cluster: pd has no quorum, using the cached membership", "cached_applied_index", w.snap.AppliedIndex)
		}
		w.source, w.lastErr = SourceCache, "pd has no quorum"
	}
	w.mu.Unlock()
	if had {
		return
	}
	w.mu.Lock()
	w.snap, w.has, w.source, w.lastErr = s, true, SourceCache, "pd has no quorum"
	w.mu.Unlock()
	w.changed(s)
}

func (w *Watcher) changed(s Snapshot) {
	if w.cfg.OnChange != nil {
		w.cfg.OnChange(s)
	}
}

func (w *Watcher) CheckRevocation(chain []*x509.Certificate) error {
	if len(chain) < 3 {
		return nil
	}
	s, ok := w.Snapshot()
	if !ok {
		return nil
	}
	if node, revoked := s.Revoked[Fingerprint(chain[1])]; revoked {
		return fmt.Errorf("%w: intermediate of %s", ErrRevoked, node)
	}
	return nil
}

var ErrRevoked = errors.New("cluster: certificate revoked")

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
