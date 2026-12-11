package cluster

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"time"
)

type PeerStore interface {
	ReconcilePeers(ctx context.Context, self string, members []Member, now time.Time) (int, error)
	ApplyTransfer(ctx context.Context, t Transfer, now time.Time) (applied bool, moved int, err error)
}

type Consumers interface {
	List(ctx context.Context) ([]string, error)
	Ensure(ctx context.Context, peer string) error
	Delete(ctx context.Context, peer string) error
}

type Links interface {
	Start(peer, url string) bool
	Stop(peer string) bool
	Running() map[string]string
}

type Users interface {
	Write(peers []string) (bool, error)
}

type ReconcilerConfig struct {
	Self      string
	Peers     PeerStore
	Consumers Consumers
	Links     Links
	Users     Users
	Logger    *slog.Logger
	Now       func() time.Time
}

type Reconciler struct {
	cfg ReconcilerConfig
	log *slog.Logger
	mu  sync.Mutex
}

func NewReconciler(cfg ReconcilerConfig) *Reconciler {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Reconciler{cfg: cfg, log: cfg.Logger.With("component", "reconciler")}
}

func (r *Reconciler) Reconcile(ctx context.Context, s Snapshot) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var errs []error
	changes := 0
	note := func(msg string, args ...any) {
		changes++
		r.log.Info("reconcile: "+msg, args...)
	}

	var active, gone []Member
	for _, m := range s.Members {
		if m.NodeID == r.cfg.Self {
			continue
		}
		if m.Active() {
			active = append(active, m)
		} else {
			gone = append(gone, m)
		}
	}

	if r.cfg.Peers != nil {
		n, err := r.cfg.Peers.ReconcilePeers(ctx, r.cfg.Self, s.Members, r.cfg.Now())
		if err != nil {
			errs = append(errs, fmt.Errorf("peers: %w", err))
		} else if n > 0 {
			note("peers table updated", "rows", n)
		}
	}

	if r.cfg.Users != nil {
		names := make([]string, len(active))
		for i, m := range active {
			names[i] = m.NodeID
		}
		if wrote, err := r.cfg.Users.Write(names); err != nil {
			errs = append(errs, fmt.Errorf("nats users: %w", err))
		} else if wrote {
			note("nats peer users rewritten", "peers", names)
		}
	}

	if r.cfg.Consumers != nil {
		have, err := r.cfg.Consumers.List(ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("list consumers: %w", err))
		} else {
			for _, m := range active {
				if slices.Contains(have, m.NodeID) {
					continue
				}
				if err := r.cfg.Consumers.Ensure(ctx, m.NodeID); err != nil {
					errs = append(errs, fmt.Errorf("consumer to-%s: %w", m.NodeID, err))
					continue
				}
				note("consumer created", "consumer", "to-"+m.NodeID)
			}
			for _, m := range gone {
				if !slices.Contains(have, m.NodeID) {
					continue
				}
				if err := r.cfg.Consumers.Delete(ctx, m.NodeID); err != nil {
					errs = append(errs, fmt.Errorf("delete consumer to-%s: %w", m.NodeID, err))
					continue
				}
				note("consumer deleted", "consumer", "to-"+m.NodeID, "status", m.Status)
			}
		}
	}

	if r.cfg.Links != nil {
		for _, m := range active {
			if m.NATSURL == "" {
				continue
			}
			if r.cfg.Links.Start(m.NodeID, m.NATSURL) {
				note("peer link started", "peer", m.NodeID, "nats", m.NATSURL)
			}
		}
		for _, m := range gone {
			if r.cfg.Links.Stop(m.NodeID) {
				note("peer link stopped", "peer", m.NodeID, "status", m.Status)
			}
		}
	}

	if r.cfg.Peers != nil {
		ts := append([]Transfer(nil), s.Transfers...)
		sort.Slice(ts, func(i, j int) bool { return ts[i].Index < ts[j].Index })
		for _, t := range ts {
			applied, moved, err := r.cfg.Peers.ApplyTransfer(ctx, t, r.cfg.Now())
			if err != nil {
				errs = append(errs, fmt.Errorf("transfer %s -> %s: %w", t.From, t.To, err))
				continue
			}
			if applied {
				note("ownership transferred", "from", t.From, "to", t.To, "rows", moved, "pd_index", t.Index)
			}
		}
	}
	return changes, errors.Join(errs...)
}

func (r *Reconciler) Run(ctx context.Context, w *Watcher, kick <-chan struct{}, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if s, ok := w.Snapshot(); ok {
			if _, err := r.Reconcile(ctx, s); err != nil && ctx.Err() == nil {
				r.log.Warn("reconcile incomplete, retrying", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-kick:
		case <-t.C:
		}
	}
}
