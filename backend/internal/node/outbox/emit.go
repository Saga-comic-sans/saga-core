package outbox

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/platform/hlc"
	"github.com/hikiuzrx/saga/pkg/json"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// IDs issues event ids (UUIDv7).
type IDs interface{ New() uuid.UUID }

// Emitter validates events and writes them to the outbox.
type Emitter struct {
	origin   string
	clock    *hlc.Clock
	ids      IDs
	now      func() time.Time
	registry Registry
}

// NewEmitter returns an Emitter for the node origin; clock is the node's single HLC.
func NewEmitter(origin string, clock *hlc.Clock, ids IDs, now func() time.Time, registry Registry) *Emitter {
	return &Emitter{origin: origin, clock: clock, ids: ids, now: now, registry: registry}
}

// Emit validates e, fills ID, Origin, HLC, SchemaVersion and OccurredAt, and inserts
// the outbox row inside tx, the caller's business transaction. A zero AggregateID
// becomes the event id (an event about itself). The outbox version column is
// written as 1: versions are local and never sent (ADR-005).
func (m *Emitter) Emit(ctx context.Context, tx pgx.Tx, e Event) (Event, error) {
	if tx == nil {
		return Event{}, fmt.Errorf("%w: Emit needs the caller's transaction", ErrInvalidEvent)
	}
	sv, err := m.registry.SchemaVersion(e.Type)
	if err != nil {
		return Event{}, err
	}
	if e.Aggregate == "" {
		return Event{}, fmt.Errorf("%w: aggregate is required", ErrInvalidEvent)
	}
	if len(e.Data) == 0 {
		e.Data = json.RawMessage(`{}`)
	}
	if !json.Valid(e.Data) {
		return Event{}, fmt.Errorf("%w: data is not valid JSON", ErrInvalidEvent)
	}
	q := sqlc.New(tx)
	peerIDs, err := m.resolve(ctx, q, e.To)
	if err != nil {
		return Event{}, err
	}

	e.ID, e.Origin, e.SchemaVersion = m.ids.New(), m.origin, sv
	e.HLC, e.OccurredAt = m.clock.Now(), m.now().UTC()
	if e.AggregateID == uuid.Nil {
		e.AggregateID = e.ID
	}
	if err := q.InsertOutboxEvent(ctx, sqlc.InsertOutboxEventParams{
		EventID: e.ID, Aggregate: e.Aggregate, AggregateID: e.AggregateID, Version: 1, Hlc: e.HLC,
		Type: e.Type, SchemaVersion: int32(sv), Data: e.Data, ToPeerIds: peerIDs, CreatedAt: e.OccurredAt,
	}); err != nil {
		return Event{}, fmt.Errorf("insert outbox event: %w", err)
	}
	return e, nil
}

// resolve maps target node ids to peer ids; nil means every peer.
func (m *Emitter) resolve(ctx context.Context, q *sqlc.Queries, to Targets) ([]uuid.UUID, error) {
	if len(to) == 0 {
		return nil, ErrNoTargets
	}
	if to.Broadcast() {
		return nil, nil
	}
	for i, t := range to {
		switch {
		case t == All:
			return nil, fmt.Errorf("%w: %q cannot be combined with node ids", ErrBadTargets, All)
		case t == m.origin:
			return nil, fmt.Errorf("%w %q", ErrSelfTarget, t)
		case slices.Contains(to[:i], t):
			return nil, fmt.Errorf("%w: %q listed twice", ErrBadTargets, t)
		}
	}
	rows, err := q.ResolveOutboxTargets(ctx, to)
	if err != nil {
		return nil, fmt.Errorf("resolve targets: %w", err)
	}
	byNode := make(map[string]sqlc.ResolveOutboxTargetsRow, len(rows))
	for _, r := range rows {
		byNode[r.NodeID] = r
	}
	ids := make([]uuid.UUID, len(to))
	for i, t := range to {
		r, ok := byNode[t]
		switch {
		case !ok:
			return nil, fmt.Errorf("%w %q", ErrUnknownTarget, t)
		case r.IsSelf:
			return nil, fmt.Errorf("%w %q", ErrSelfTarget, t)
		}
		ids[i] = r.ID
	}
	return ids, nil
}
