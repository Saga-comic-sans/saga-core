package domain

import (
	"context"
	"errors"
)

// RequireAdmin returns the actor of ctx when they are an admin. Otherwise it
// records a "deny" audit row for what (in its own transaction, since the
// refused write never happens) and returns ErrForbidden.
func RequireAdmin(ctx context.Context, txr TxRunner, audit Auditor, clock Clock, what string) (Actor, error) {
	a, err := ActorFrom(ctx)
	if err != nil {
		return Actor{}, err
	}
	if a.Admin {
		return a, nil
	}
	err = txr.InTx(ctx, func(ctx context.Context, tx Tx) error {
		return audit.Record(ctx, tx, a.Entry(clock.Now(), "deny", what))
	})
	return Actor{}, errors.Join(ErrForbidden, err)
}
