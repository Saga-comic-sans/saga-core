package domain

import (
	"context"
	"errors"
)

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

// RequirePermission returns ErrForbidden, and audits the denial, unless the actor's role allows the action.
func RequirePermission(ctx context.Context, txr TxRunner, audit Auditor, clock Clock, action, objectType string, depts []string, network bool) error {
	a, err := ActorFrom(ctx)
	if err != nil {
		return err
	}
	if a.Can(action, objectType, depts, network) {
		return nil
	}
	err = txr.InTx(ctx, func(ctx context.Context, tx Tx) error {
		return audit.Record(ctx, tx, a.Entry(clock.Now(), "deny", action+" "+objectType))
	})
	return errors.Join(ErrForbidden, err)
}
