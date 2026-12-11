package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/platform/hlc"
)

// Stats is the outbox backlog reported by /healthz; Unpublished is capped at 100000.
type Stats struct {
	Unpublished      int64   `json:"unpublished"`
	OldestAgeSeconds float64 `json:"oldest_age_seconds"`
}

// ReadStats counts unpublished rows and the age of the oldest one at now.
func ReadStats(ctx context.Context, db sqlc.DBTX, now time.Time) (Stats, error) {
	r, err := sqlc.New(db).OutboxStats(ctx, now)
	if err != nil {
		return Stats{}, fmt.Errorf("outbox stats: %w", err)
	}
	return Stats{Unpublished: r.Unpublished, OldestAgeSeconds: max(r.OldestAgeSeconds, 0)}, nil
}

// LastHLC is the highest HLC stored in the outbox or the inbox, the seed of the node's clock.
func LastHLC(ctx context.Context, db sqlc.DBTX) (int64, error) {
	v, err := sqlc.New(db).MaxHLC(ctx)
	if err != nil {
		return 0, fmt.Errorf("max hlc: %w", err)
	}
	return v, nil
}

// SeedClock returns the node's HLC, seeded from the outbox and the inbox so a restart never goes back in time.
func SeedClock(ctx context.Context, db sqlc.DBTX, now func() time.Time, opts ...hlc.Option) (*hlc.Clock, error) {
	last, err := LastHLC(ctx, db)
	if err != nil {
		return nil, err
	}
	return hlc.New(now, last, opts...), nil
}
