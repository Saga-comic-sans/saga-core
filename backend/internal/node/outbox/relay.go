package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/pkg/json"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var errPublish = errors.New("outbox: publish failed")

// RelayConfig tunes the relay; zero fields take the defaults below.
type RelayConfig struct {
	Origin     string
	BatchSize  int           // rows per transaction, default 500
	Tick       time.Duration // safety tick and standby poll, default 30 s
	MinBackoff time.Duration // first retry after a failed publish, default 500 ms
	MaxBackoff time.Duration // backoff cap, default 30 s
	// PublishTimeout bounds one Publish, so a hung publisher cannot hold the batch transaction open; default 10 s.
	PublishTimeout time.Duration
	Now            func() time.Time
}

// Relay publishes committed outbox rows in order. Only one relay per database is
// active at a time: the others wait on a session advisory lock.
type Relay struct {
	pool *pgxpool.Pool
	pub  Publisher
	log  *slog.Logger
	cfg  RelayConfig
}

func NewRelay(pool *pgxpool.Pool, pub Publisher, logger *slog.Logger, cfg RelayConfig) *Relay {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 500
	}
	if cfg.Tick <= 0 {
		cfg.Tick = 30 * time.Second
	}
	if cfg.MinBackoff <= 0 {
		cfg.MinBackoff = 500 * time.Millisecond
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = 30 * time.Second
	}
	if cfg.PublishTimeout <= 0 {
		cfg.PublishTimeout = 10 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Relay{pool: pool, pub: pub, log: logger, cfg: cfg}
}

// Run relays until ctx is done, reconnecting after connection errors. It returns nil on shutdown.
func (r *Relay) Run(ctx context.Context) error {
	reconnect := time.Second
	for {
		active := false
		err := r.session(ctx, &active)
		if ctx.Err() != nil {
			return nil
		}
		if active {
			reconnect = time.Second
		}
		r.log.WarnContext(ctx, "outbox relay disconnected", "err", err, "retry_in", reconnect.String())
		if !sleep(ctx, reconnect) {
			return nil
		}
		reconnect = min(reconnect*2, r.cfg.MaxBackoff)
	}
}

// session holds one dedicated connection: it owns the advisory lock and the LISTEN.
func (r *Relay) session(ctx context.Context, active *bool) error {
	c, err := r.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	conn := c.Hijack()
	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = conn.Close(cctx)
	}()
	q := sqlc.New(conn)
	for {
		ok, err := q.TryOutboxRelayLock(ctx)
		if err != nil {
			return fmt.Errorf("relay lock: %w", err)
		}
		if ok {
			break
		}
		if !sleep(ctx, r.cfg.Tick) {
			return ctx.Err()
		}
	}
	if err := q.ListenOutbox(ctx); err != nil {
		return fmt.Errorf("listen outbox: %w", err)
	}
	*active = true
	r.log.InfoContext(ctx, "outbox relay active")

	failures, retryAt := 0, time.Time{}
	for {
		if failures == 0 || !r.cfg.Now().Before(retryAt) {
			// batches run on pool connections: make sure the lock holder is still alive first
			if err := conn.Ping(ctx); err != nil {
				return fmt.Errorf("relay lock connection: %w", err)
			}
			switch err := r.drain(ctx); {
			case err == nil:
				failures = 0
			case ctx.Err() != nil:
				return ctx.Err()
			case errors.Is(err, errPublish):
				failures++
				wait := r.backoff(failures)
				retryAt = r.cfg.Now().Add(wait)
				r.log.WarnContext(ctx, "outbox publish failed", "err", err, "attempt", failures, "retry_in", wait.String())
			default:
				return err
			}
		}
		wait := r.cfg.Tick
		if failures > 0 {
			wait = max(retryAt.Sub(r.cfg.Now()), time.Millisecond)
		}
		wctx, cancel := context.WithTimeout(ctx, wait)
		_, err := conn.WaitForNotification(wctx)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && !errors.Is(err, context.DeadlineExceeded) && !pgconn.Timeout(err) {
			return fmt.Errorf("wait for outbox notification: %w", err)
		}
	}
}

func (r *Relay) backoff(failures int) time.Duration {
	d := r.cfg.MinBackoff
	for i := 1; i < failures && d < r.cfg.MaxBackoff; i++ {
		d *= 2
	}
	return min(d, r.cfg.MaxBackoff)
}

func (r *Relay) drain(ctx context.Context) error {
	for {
		n, err := r.batch(ctx)
		if err != nil {
			return err
		}
		if n < r.cfg.BatchSize {
			return nil
		}
	}
}

// batch publishes up to BatchSize rows in order, stops at the first failure and
// marks only the rows whose every message was published.
func (r *Relay) batch(ctx context.Context) (int, error) {
	var n int
	var pubErr error
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		rows, err := q.ListUnpublishedOutbox(ctx, int32(r.cfg.BatchSize))
		if err != nil {
			return fmt.Errorf("list unpublished: %w", err)
		}
		n = len(rows)
		done := make([]uuid.UUID, 0, n)
		for _, row := range rows {
			var sends []send
			if sends, pubErr = r.publish(ctx, row); pubErr != nil {
				break
			}
			for _, sd := range sends {
				if err := q.InsertOutboxSend(ctx, sqlc.InsertOutboxSendParams{EventID: row.EventID, Target: sd.target, StreamSeq: int64(sd.seq)}); err != nil {
					return fmt.Errorf("record send: %w", err)
				}
			}
			done = append(done, row.EventID)
		}
		if len(done) == 0 {
			return nil
		}
		return q.MarkOutboxPublished(ctx, sqlc.MarkOutboxPublishedParams{PublishedAt: r.cfg.Now(), EventIds: done})
	})
	if err != nil {
		return n, fmt.Errorf("relay batch: %w", err)
	}
	if pubErr != nil {
		return n, fmt.Errorf("%w: %w", errPublish, pubErr)
	}
	return n, nil
}

type send struct {
	target string
	seq    uint64
}

func (r *Relay) publish(ctx context.Context, row sqlc.ListUnpublishedOutboxRow) ([]send, error) {
	e := r.event(row)
	data, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("marshal event %s: %w", e.ID, err)
	}
	if len(e.To) == 0 {
		r.log.WarnContext(ctx, "outbox event has no resolvable target, skipped", "event_id", e.ID, "type", e.Type)
		return nil, nil
	}
	var sends []send
	seqPub, withSeq := r.pub.(SeqPublisher)
	for i, subject := range Subjects(e) {
		pctx, cancel := context.WithTimeout(ctx, r.cfg.PublishTimeout)
		var seq uint64
		if withSeq {
			seq, err = seqPub.PublishSeq(pctx, subject, MsgID(e, e.To[i]), data)
		} else {
			err = r.pub.Publish(pctx, subject, MsgID(e, e.To[i]), data)
		}
		cancel()
		if err != nil {
			return nil, fmt.Errorf("publish %s: %w", subject, err)
		}
		if withSeq {
			sends = append(sends, send{target: string(e.To[i]), seq: seq})
		}
	}
	return sends, nil
}

func (r *Relay) event(row sqlc.ListUnpublishedOutboxRow) Event {
	to := Targets(row.ToNodes)
	if row.ToAll {
		to = Targets{All}
	}
	return Event{
		ID: row.EventID, Origin: r.cfg.Origin, To: to, Type: row.Type, Aggregate: row.Aggregate,
		AggregateID: row.AggregateID, HLC: row.Hlc, SchemaVersion: int(row.SchemaVersion),
		OccurredAt: row.CreatedAt.UTC(), Data: row.Data,
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
