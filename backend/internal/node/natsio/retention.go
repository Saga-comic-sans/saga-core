package natsio

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

const AlertFraction = 0.8

type RetentionStatus struct {
	Pending          uint64  `json:"pending"`
	OldestPendingAge float64 `json:"oldest_pending_age_seconds"`
	Alert            bool    `json:"alert"`
	Expired          int64   `json:"expired"`
}

type ExpiredMarker func(ctx context.Context, peer string, from, to uint64, at time.Time) (int64, error)

type Retention struct {
	JS     jetstream.JetStream
	Self   string
	MaxAge time.Duration
	Mark   ExpiredMarker
	Logger *slog.Logger
	Now    func() time.Time

	mu     sync.Mutex
	status map[string]RetentionStatus
}

func (r *Retention) Status() map[string]RetentionStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]RetentionStatus, len(r.status))
	for k, v := range r.status {
		out[k] = v
	}
	return out
}

func (r *Retention) Check(ctx context.Context) error {
	st, err := r.JS.Stream(ctx, StreamName(r.Self))
	if err != nil {
		return err
	}
	info, err := st.Info(ctx)
	if err != nil {
		return err
	}
	first := info.State.FirstSeq
	now := r.Now()
	out := map[string]RetentionStatus{}
	names := st.ConsumerNames(ctx)
	for name := range names.Name() {
		peer, ok := strings.CutPrefix(name, "to-")
		if !ok {
			continue
		}
		c, err := st.Consumer(ctx, name)
		if err != nil {
			continue
		}
		ci, err := c.Info(ctx)
		if err != nil {
			continue
		}
		rs := r.status[peer]
		rs.Pending = ci.NumPending + uint64(ci.NumAckPending)
		rs.OldestPendingAge, rs.Alert = 0, false
		oldest := ci.AckFloor.Stream + 1
		if oldest < first && r.Mark != nil {
			n, err := r.Mark(ctx, peer, oldest, first-1, now)
			if err != nil {
				r.Logger.Warn("mark expired sends failed", "peer", peer, "err", err)
			} else if n > 0 {
				rs.Expired += n
				r.Logger.Warn("sends expired before the peer consumed them", "peer", peer, "events", n, "from_seq", oldest, "to_seq", first-1)
			}
		}
		if rs.Pending > 0 {
			seq := max(oldest, first)
			if msg, err := st.GetMsg(ctx, seq); err == nil {
				rs.OldestPendingAge = now.Sub(msg.Time).Seconds()
				if rs.OldestPendingAge >= AlertFraction*r.MaxAge.Seconds() {
					rs.Alert = true
					r.Logger.Warn("undelivered sends near retention", "peer", peer, "oldest_age", now.Sub(msg.Time).Round(time.Second), "max_age", r.MaxAge, "pending", rs.Pending)
				}
			}
		}
		out[peer] = rs
	}
	r.mu.Lock()
	r.status = out
	r.mu.Unlock()
	return names.Err()
}

func (r *Retention) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := r.Check(ctx); err != nil && ctx.Err() == nil {
			r.Logger.Debug("retention check failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
