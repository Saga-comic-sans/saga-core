package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// eventPayload is the JSON sent on the saga_events channel.
type eventPayload struct {
	Name    string     `json:"name"`
	ID      uuid.UUID  `json:"id"`
	StaffID *uuid.UUID `json:"staffId,omitempty"`
}

// Publish implements domain.Publisher: pg_notify inside tx, delivered to the
// listeners when tx commits.
func (s *Store) Publish(ctx context.Context, tx domain.Tx, e domain.Event) error {
	if _, ok := tx.(pgx.Tx); !ok {
		return errors.New("events: Publish needs the caller's transaction")
	}
	b, err := json.Marshal(eventPayload{Name: e.Name, ID: e.ID, StaffID: e.StaffID})
	if err != nil {
		return err
	}
	return mapErr(s.Q(tx).PublishEvent(ctx, string(b)))
}

// Enqueue implements domain.Outbox.
func (s *Store) Enqueue(ctx context.Context, tx domain.Tx, e domain.OutboxEvent) error {
	if _, ok := tx.(pgx.Tx); !ok {
		return errors.New("outbox: Enqueue needs the caller's transaction")
	}
	data, err := json.Marshal(e.Data)
	if err != nil {
		return fmt.Errorf("outbox data: %w", err)
	}
	return mapErr(s.Q(tx).InsertOutbox(ctx, sqlc.InsertOutboxParams{
		EventID: e.ID, Aggregate: e.Aggregate, AggregateID: e.AggregateID, Version: int32(e.Version),
		Hlc: domain.HLC(e.At), Type: e.Type, SchemaVersion: 1, Data: data, CreatedAt: e.At,
	}))
}

// subBuffer is how many events a slow subscriber may lag behind before
// events to it are dropped (it refetches on the next one anyway).
const subBuffer = 32

type subscriber struct {
	staffID uuid.UUID
	ch      chan domain.Event
}

// Listener holds one connection on LISTEN saga_events and fans the events out
// to the subscribed streams. It implements domain.EventStream.
type Listener struct {
	pool *pgxpool.Pool
	log  *slog.Logger

	mu     sync.Mutex
	subs   map[*subscriber]struct{}
	closed bool
}

var _ domain.EventStream = (*Listener)(nil)

// NewListener returns a listener on pool; Run starts it.
func NewListener(pool *pgxpool.Pool, logger *slog.Logger) *Listener {
	return &Listener{pool: pool, log: logger, subs: map[*subscriber]struct{}{}}
}

// Subscribe implements domain.EventStream: events for everyone and for staffID.
func (l *Listener) Subscribe(staffID uuid.UUID) (<-chan domain.Event, func()) {
	s := &subscriber{staffID: staffID, ch: make(chan domain.Event, subBuffer)}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		close(s.ch)
		return s.ch, func() {}
	}
	l.subs[s] = struct{}{}
	return s.ch, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if _, ok := l.subs[s]; ok {
			delete(l.subs, s)
			close(s.ch)
		}
	}
}

// Broadcast hands e to every subscriber allowed to see it, never blocking.
func (l *Listener) Broadcast(e domain.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for s := range l.subs {
		if e.StaffID != nil && *e.StaffID != s.staffID {
			continue
		}
		select {
		case s.ch <- e:
		default:
			// Full: this stream lags. Swap the oldest event for a sync so the tab
			// refetches everything instead of missing a change.
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- domain.Event{Name: domain.EventSync}:
			default:
			}
		}
	}
}

// Run listens until ctx ends, reconnecting with backoff when the connection
// drops. After a reconnect it sends a sync event, since notifications sent
// while it was away are lost. When it returns, every subscription is closed.
func (l *Listener) Run(ctx context.Context) {
	defer l.closeAll()
	backoff, resync := time.Second, false
	for ctx.Err() == nil {
		err := l.listen(ctx, resync, func() { backoff = time.Second })
		if ctx.Err() != nil {
			return
		}
		l.log.WarnContext(ctx, "events listener disconnected", "err", err, "retry_in", backoff.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff, resync = min(backoff*2, 30*time.Second), true
	}
}

func (l *Listener) listen(ctx context.Context, resync bool, connected func()) error {
	c, err := l.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := c.Hijack() // a LISTEN connection never goes back to the pool
	defer func() {
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(cctx)
	}()
	if err := sqlc.New(conn).ListenEvents(ctx); err != nil {
		return err
	}
	connected()
	if resync {
		l.Broadcast(domain.Event{Name: domain.EventSync})
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var p eventPayload
		if err := json.Unmarshal([]byte(n.Payload), &p); err != nil {
			l.log.WarnContext(ctx, "events: bad payload", "err", err)
			continue
		}
		l.Broadcast(domain.Event{Name: p.Name, ID: p.ID, StaffID: p.StaffID})
	}
}

func (l *Listener) closeAll() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	for s := range l.subs {
		close(s.ch)
		delete(l.subs, s)
	}
}
