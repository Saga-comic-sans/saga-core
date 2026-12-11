// Package store implements the domain's repositories, transaction runner and
// auditor on PostgreSQL through sqlc.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Store is the node's PostgreSQL. It implements domain.TxRunner,
// domain.Auditor, identity.Repo and platform.Repo.
type Store struct {
	pool *pgxpool.Pool
	ids  domain.IDs
}

// New returns a Store on pool; ids makes the audit row ids.
func New(pool *pgxpool.Pool, ids domain.IDs) *Store {
	return &Store{pool: pool, ids: ids}
}

// InTx runs fn in one transaction.
func (s *Store) InTx(ctx context.Context, fn func(ctx context.Context, tx domain.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

// Q returns the queries bound to tx, or to the pool when tx is nil.
func (s *Store) Q(tx domain.Tx) *sqlc.Queries {
	if t, ok := tx.(pgx.Tx); ok {
		return sqlc.New(t)
	}
	return sqlc.New(s.pool)
}

// Record appends e to the audit chain. Writers take turns on an advisory lock,
// and the id is made after the lock so append order and id order agree.
func (s *Store) Record(ctx context.Context, tx domain.Tx, e domain.AuditEntry) error {
	if _, ok := tx.(pgx.Tx); !ok {
		return errors.New("audit: Record needs the caller's transaction")
	}
	q := s.Q(tx)
	if err := q.LockAuditChain(ctx); err != nil {
		return fmt.Errorf("audit lock: %w", err)
	}
	prev, err := q.LastAuditHash(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("audit head: %w", err)
	}
	node := ""
	if ns, err := q.GetNodeSettings(ctx); err == nil {
		node = ns.NodeID
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("audit node: %w", err)
	}
	id := s.ids.New()
	var objType *string
	if e.ObjectType != "" {
		objType = &e.ObjectType
	}
	return q.InsertAuditEvent(ctx, sqlc.InsertAuditEventParams{
		ID: id, ActorID: pgUUID(e.ActorID), ActorName: e.ActorName, Action: e.Action, Target: e.Target,
		ObjectType: objType, ObjectID: pgUUID(e.ObjectID), NodeID: node, At: e.At,
		PrevHash: prev, Hash: domain.AuditHash(prev, id, e.ActorID, e.Action, e.Target, node),
	})
}

// mapErr turns driver errors into domain errors.
func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" { // unique_violation
		return fmt.Errorf("%w: %s", domain.ErrConflict, pg.ConstraintName)
	}
	return err
}

func pgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func fromPgUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	u := uuid.UUID(id.Bytes)
	return &u
}

func pgTime(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func at(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func fromPgTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}
