package inbox

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/internal/platform/hlc"
)

// ErrUnknownOrigin means the sender is not in peers; redelivery cannot fix it.
var ErrUnknownOrigin = errors.New("inbox: unknown origin")

// Beginner opens a transaction (a *pgxpool.Pool).
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Process applies env exactly once: in one transaction it records the event id
// in the inbox and runs apply. A duplicate returns false, nil without calling
// apply; an apply error rolls back the inbox row so a redelivery retries it.
// The caller acks the message only after Process returns a nil error.
func Process(ctx context.Context, db Beginner, clock *hlc.Clock, env outbox.Event, apply func(ctx context.Context, tx pgx.Tx) error) (bool, error) {
	if _, err := clock.Update(env.HLC); err != nil {
		return false, fmt.Errorf("inbox %s: %w", env.ID, err)
	}
	processed := false
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		n, err := sqlc.New(tx).InsertInboxIfAbsent(ctx, sqlc.InsertInboxIfAbsentParams{
			EventID: env.ID, OriginNode: env.Origin, Type: env.Type, Hlc: env.HLC,
		})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23502" {
			return fmt.Errorf("%w %q", ErrUnknownOrigin, env.Origin)
		}
		if err != nil {
			return fmt.Errorf("insert inbox: %w", err)
		}
		if n == 0 {
			return nil
		}
		if err := apply(ctx, tx); err != nil {
			return err
		}
		processed = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("inbox %s: %w", env.ID, err)
	}
	return processed, nil
}
