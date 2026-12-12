//go:build integration

package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/api"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/internal/node/inbox"
	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/internal/node/store"
	"github.com/hikiuzrx/saga/internal/platform/hlc"
	"github.com/hikiuzrx/saga/internal/platform/ids"
	"github.com/hikiuzrx/saga/pkg/json"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

type outboxEnv struct {
	*env
	clock   *hlc.Clock
	emitter *outbox.Emitter
	events  store.Events
}

func setupOutbox(t *testing.T) *outboxEnv {
	t.Helper()
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(), "TRUNCATE outbox, inbox"); err != nil {
		t.Fatal(err)
	}
	clock, err := outbox.SeedClock(context.Background(), e.pool, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	em := outbox.NewEmitter("node-a", clock, ids.UUIDv7{}, time.Now, outbox.DefaultRegistry)
	return &outboxEnv{env: e, clock: clock, emitter: em, events: store.NewEvents(em)}
}

func (o *outboxEnv) emit(t *testing.T, to ...string) outbox.Event {
	t.Helper()
	var ev outbox.Event
	err := pgx.BeginFunc(context.Background(), o.pool, func(tx pgx.Tx) error {
		var err error
		ev, err = o.emitter.Emit(context.Background(), tx, outbox.Event{Type: outbox.TypePing, Aggregate: "node", To: to})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func (o *outboxEnv) outboxRows(t *testing.T) (total, unpublished int) {
	t.Helper()
	err := o.pool.QueryRow(context.Background(),
		"SELECT count(*), count(*) FILTER (WHERE published_at IS NULL) FROM outbox").Scan(&total, &unpublished)
	if err != nil {
		t.Fatal(err)
	}
	return total, unpublished
}

func (o *outboxEnv) published(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var ok bool
	if err := o.pool.QueryRow(context.Background(),
		"SELECT published_at IS NOT NULL FROM outbox WHERE event_id = $1", id).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

type runningRelay struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (r *runningRelay) stop() {
	r.cancel()
	<-r.done
}

func (o *outboxEnv) startRelay(t *testing.T, pub outbox.Publisher, cfg outbox.RelayConfig) *runningRelay {
	t.Helper()
	cfg.Origin = "node-a"
	ctx, cancel := context.WithCancel(context.Background())
	r := &runningRelay{cancel: cancel, done: make(chan struct{})}
	relay := outbox.NewRelay(o.pool, pub, discard, cfg)
	go func() {
		defer close(r.done)
		if err := relay.Run(ctx); err != nil {
			t.Errorf("relay: %v", err)
		}
	}()
	t.Cleanup(r.stop)
	return r
}

func eventually(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("not within %s: %s", within, what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func msgIDs(msgs []outbox.Message) []string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		out[i] = m.MsgID
	}
	return out
}

func TestOutboxEmit(t *testing.T) {
	o := setupOutbox(t)
	ctx := context.Background()

	t.Run("1 rolled-back business transaction leaves no outbox row", func(t *testing.T) {
		boom := errors.New("business write failed")
		err := o.db.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			if _, err := o.events.Emit(ctx, tx, domain.PeerEvent{Type: domain.EventTypePing, Aggregate: "node", To: []string{"node-b"}}); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		if total, _ := o.outboxRows(t); total != 0 {
			t.Fatalf("%d outbox rows after rollback", total)
		}
	})

	t.Run("2 invalid events are refused and nothing is written", func(t *testing.T) {
		cases := map[string]struct {
			e    outbox.Event
			want error
		}{
			"unknown type":       {outbox.Event{Type: "patient.teleport", Aggregate: "node", To: outbox.Targets{"node-b"}}, outbox.ErrUnknownType},
			"unknown peer":       {outbox.Event{Type: outbox.TypePing, Aggregate: "node", To: outbox.Targets{"node-z"}}, outbox.ErrUnknownTarget},
			"self as target":     {outbox.Event{Type: outbox.TypePing, Aggregate: "node", To: outbox.Targets{"node-a"}}, outbox.ErrSelfTarget},
			"no target":          {outbox.Event{Type: outbox.TypePing, Aggregate: "node"}, outbox.ErrNoTargets},
			"all mixed with ids": {outbox.Event{Type: outbox.TypePing, Aggregate: "node", To: outbox.Targets{"all", "node-b"}}, outbox.ErrBadTargets},
			"duplicate target":   {outbox.Event{Type: outbox.TypePing, Aggregate: "node", To: outbox.Targets{"node-b", "node-b"}}, outbox.ErrBadTargets},
			"bad data":           {outbox.Event{Type: outbox.TypePing, Aggregate: "node", To: outbox.Targets{"node-b"}, Data: []byte("{")}, outbox.ErrInvalidEvent},
		}
		for name, tc := range cases {
			var emitErr error
			// the caller commits anyway: a refused event must not have written anything
			if err := pgx.BeginFunc(ctx, o.pool, func(tx pgx.Tx) error {
				_, emitErr = o.emitter.Emit(ctx, tx, tc.e)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if !errors.Is(emitErr, tc.want) {
				t.Errorf("%s: err = %v, want %v", name, emitErr, tc.want)
			}
		}
		if total, _ := o.outboxRows(t); total != 0 {
			t.Fatalf("%d outbox rows after refused events", total)
		}
		err := o.db.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			_, err := o.events.Emit(ctx, tx, domain.PeerEvent{Type: domain.EventTypePing, Aggregate: "node", To: []string{"node-z"}})
			return err
		})
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("store adapter maps an unknown peer to %v, want a validation error", err)
		}
	})

	t.Run("emit fills the envelope", func(t *testing.T) {
		before := o.clock.Last()
		ev := o.emit(t, "node-b")
		if ev.ID.Version() != 7 || ev.Origin != "node-a" || ev.HLC <= before || ev.SchemaVersion != 1 || ev.AggregateID != ev.ID || string(ev.Data) != "{}" {
			t.Fatalf("envelope %+v", ev)
		}
		var to []uuid.UUID
		if err := o.pool.QueryRow(ctx, "SELECT to_peer_ids FROM outbox WHERE event_id = $1", ev.ID).Scan(&to); err != nil {
			t.Fatal(err)
		}
		if len(to) != 1 || to[0].String() != o.hospital(t, "node-b") {
			t.Fatalf("to_peer_ids = %v", to)
		}
		all := o.emit(t, outbox.All)
		var isNull bool
		if err := o.pool.QueryRow(ctx, "SELECT to_peer_ids IS NULL FROM outbox WHERE event_id = $1", all.ID).Scan(&isNull); err != nil || !isNull {
			t.Fatalf("broadcast to_peer_ids NULL = %v, %v", isNull, err)
		}
	})
}

func TestOutboxRelay(t *testing.T) {
	o := setupOutbox(t)

	t.Run("3 an insert wakes the relay within 1 s", func(t *testing.T) {
		pub := &outbox.MemoryPublisher{}
		o.startRelay(t, pub, outbox.RelayConfig{Tick: time.Hour})
		first := o.emit(t, "node-b")
		eventually(t, 5*time.Second, "startup drain", func() bool { return len(pub.Messages()) == 1 })
		second := o.emit(t, "node-c")
		start := time.Now()
		eventually(t, time.Second, "NOTIFY wake-up", func() bool { return len(pub.Messages()) == 2 })
		t.Logf("woken after %s", time.Since(start))
		if got := msgIDs(pub.Messages()); !slices.Equal(got, []string{first.ID.String(), second.ID.String()}) {
			t.Fatalf("msg ids %v", got)
		}
		var env outbox.Event
		if err := json.Unmarshal(pub.Messages()[1].Data, &env); err != nil || env.ID != second.ID || env.Origin != "node-a" || env.HLC != second.HLC {
			t.Fatalf("published envelope %+v, %v", env, err)
		}
	})

	t.Run("4 publishes in created_at order and marks rows published", func(t *testing.T) {
		o.truncate(t)
		var want []string
		for range 5 {
			want = append(want, o.emit(t, "node-b").ID.String())
		}
		pub := &outbox.MemoryPublisher{}
		o.startRelay(t, pub, outbox.RelayConfig{Tick: time.Hour, BatchSize: 2})
		eventually(t, 5*time.Second, "5 published", func() bool { _, n := o.outboxRows(t); return n == 0 })
		if got := msgIDs(pub.Messages()); !slices.Equal(got, want) {
			t.Fatalf("order %v, want %v", got, want)
		}
	})

	t.Run("5 a failing publish stops the batch, keeps order and resumes", func(t *testing.T) {
		o.truncate(t)
		var evs []outbox.Event
		for range 5 {
			evs = append(evs, o.emit(t, "node-b"))
		}
		var attempts atomic.Int32
		pub := &outbox.MemoryPublisher{}
		pub.SetFail(func(m outbox.Message) error {
			if m.MsgID == evs[2].ID.String() {
				attempts.Add(1)
				return errors.New("nats down")
			}
			return nil
		})
		o.startRelay(t, pub, outbox.RelayConfig{Tick: time.Hour, MinBackoff: 50 * time.Millisecond, MaxBackoff: 200 * time.Millisecond})
		eventually(t, 5*time.Second, "event 3 retried", func() bool { return attempts.Load() >= 2 })
		for i, e := range evs {
			if got, want := o.published(t, e.ID), i < 2; got != want {
				t.Fatalf("event %d published = %v, want %v", i+1, got, want)
			}
		}
		if got := msgIDs(pub.Messages()); !slices.Equal(got, []string{evs[0].ID.String(), evs[1].ID.String()}) {
			t.Fatalf("published during the outage: %v", got)
		}
		pub.SetFail(nil)
		eventually(t, 5*time.Second, "recovered", func() bool { _, n := o.outboxRows(t); return n == 0 })
		var want []string
		for _, e := range evs {
			want = append(want, e.ID.String())
		}
		if got := msgIDs(pub.Messages()); !slices.Equal(got, want) {
			t.Fatalf("order after recovery %v, want %v", got, want)
		}
	})

	t.Run("6 a multi-target event is one publish per target with distinct msg ids", func(t *testing.T) {
		o.truncate(t)
		multi := o.emit(t, "node-b", "node-c")
		all := o.emit(t, outbox.All)
		pub := &outbox.MemoryPublisher{}
		o.startRelay(t, pub, outbox.RelayConfig{Tick: time.Hour})
		eventually(t, 5*time.Second, "published", func() bool { _, n := o.outboxRows(t); return n == 0 })
		got := pub.Messages()
		want := []outbox.Message{
			{Subject: "saga.node-a.to.node-b.ping", MsgID: multi.ID.String() + ":node-b"},
			{Subject: "saga.node-a.to.node-c.ping", MsgID: multi.ID.String() + ":node-c"},
			{Subject: "saga.node-a.to.all.ping", MsgID: all.ID.String()},
		}
		if len(got) != len(want) {
			t.Fatalf("got %d messages, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i].Subject != want[i].Subject || got[i].MsgID != want[i].MsgID {
				t.Fatalf("message %d = %s %s, want %s %s", i, got[i].Subject, got[i].MsgID, want[i].Subject, want[i].MsgID)
			}
		}
	})

	t.Run("7 of two relays only one processes, the other takes over when it stops", func(t *testing.T) {
		o.truncate(t)
		pubA, pubB := &outbox.MemoryPublisher{}, &outbox.MemoryPublisher{}
		cfg := outbox.RelayConfig{Tick: 100 * time.Millisecond}
		ra := o.startRelay(t, pubA, cfg)
		rb := o.startRelay(t, pubB, cfg)
		for range 5 {
			o.emit(t, "node-b")
		}
		eventually(t, 5*time.Second, "published", func() bool { _, n := o.outboxRows(t); return n == 0 })
		time.Sleep(300 * time.Millisecond)
		a, b := len(pubA.Messages()), len(pubB.Messages())
		if a+b != 5 || (a != 0 && b != 0) {
			t.Fatalf("relay A published %d, relay B %d; want all 5 from one of them", a, b)
		}
		active, standbyPub := ra, pubB
		if b > 0 {
			active, standbyPub = rb, pubA
		}
		active.stop()
		last := o.emit(t, "node-c")
		eventually(t, 5*time.Second, "standby took over", func() bool {
			return slices.Contains(msgIDs(standbyPub.Messages()), last.ID.String())
		})
	})

	t.Run("8 a crash between publish and mark re-publishes with the same msg id", func(t *testing.T) {
		o.truncate(t)
		ev := o.emit(t, "node-b")
		var crash atomic.Pointer[runningRelay]
		pub1 := &outbox.MemoryPublisher{Published: func(outbox.Message) {
			for crash.Load() == nil {
				time.Sleep(time.Millisecond)
			}
			crash.Load().cancel()
		}}
		r1 := o.startRelay(t, pub1, outbox.RelayConfig{Tick: time.Hour})
		crash.Store(r1)
		<-r1.done
		if len(pub1.Messages()) != 1 || o.published(t, ev.ID) {
			t.Fatalf("after crash: %d messages, published = %v", len(pub1.Messages()), o.published(t, ev.ID))
		}
		pub2 := &outbox.MemoryPublisher{}
		o.startRelay(t, pub2, outbox.RelayConfig{Tick: time.Hour})
		eventually(t, 5*time.Second, "re-published", func() bool { return o.published(t, ev.ID) })
		if got := msgIDs(pub2.Messages()); !slices.Equal(got, msgIDs(pub1.Messages())) {
			t.Fatalf("re-published msg ids %v, first attempt %v", got, msgIDs(pub1.Messages()))
		}
	})
}

type hangOnce struct {
	hung atomic.Bool
	outbox.MemoryPublisher
}

func (h *hangOnce) Publish(ctx context.Context, subject, msgID string, data []byte) error {
	if h.hung.CompareAndSwap(false, true) {
		<-ctx.Done()
		return ctx.Err()
	}
	return h.MemoryPublisher.Publish(ctx, subject, msgID, data)
}

func TestOutboxRelayPublishTimeout(t *testing.T) {
	o := setupOutbox(t)
	ev := o.emit(t, "node-b")
	pub := &hangOnce{}
	o.startRelay(t, pub, outbox.RelayConfig{Tick: time.Hour, PublishTimeout: 100 * time.Millisecond, MinBackoff: 50 * time.Millisecond})
	eventually(t, 5*time.Second, "published after the hung publish timed out", func() bool { return o.published(t, ev.ID) })
	if got := msgIDs(pub.Messages()); !slices.Equal(got, []string{ev.ID.String()}) {
		t.Fatalf("msg ids %v", got)
	}
}

func (o *outboxEnv) truncate(t *testing.T) {
	t.Helper()
	if _, err := o.pool.Exec(context.Background(), "TRUNCATE outbox, inbox"); err != nil {
		t.Fatal(err)
	}
}

func TestInboxProcess(t *testing.T) {
	o := setupOutbox(t)
	ctx := context.Background()
	remote := outbox.Event{
		ID: uuid.New(), Origin: "node-b", To: outbox.Targets{"node-a"}, Type: outbox.TypePing, Aggregate: "node",
		HLC: hlc.Pack(time.Now(), 0), SchemaVersion: 1, OccurredAt: time.Now(), Data: []byte("{}"),
	}
	inboxRows := func(id uuid.UUID) int {
		var n int
		if err := o.pool.QueryRow(ctx, "SELECT count(*) FROM inbox WHERE event_id = $1", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("9 the same event twice applies once", func(t *testing.T) {
		applied := 0
		apply := func(context.Context, pgx.Tx) error { applied++; return nil }
		first, err := inbox.Process(ctx, o.pool, o.clock, remote, apply)
		if err != nil || !first {
			t.Fatalf("first = %v, %v", first, err)
		}
		second, err := inbox.Process(ctx, o.pool, o.clock, remote, apply)
		if err != nil || second {
			t.Fatalf("second = %v, %v", second, err)
		}
		if applied != 1 || inboxRows(remote.ID) != 1 {
			t.Fatalf("applied %d times, %d inbox rows", applied, inboxRows(remote.ID))
		}
		if o.clock.Last() <= remote.HLC {
			t.Fatalf("clock %d not moved past the remote hlc %d", o.clock.Last(), remote.HLC)
		}
	})

	t.Run("10 an apply error commits nothing and a retry processes it", func(t *testing.T) {
		ev := remote
		ev.ID = uuid.New()
		boom := errors.New("apply failed")
		_, err := inbox.Process(ctx, o.pool, o.clock, ev, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO inbox (event_id, origin_peer, type, hlc) SELECT $1, id, 'side', 0 FROM peers WHERE node_id = 'node-c'", uuid.New()); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) || inboxRows(ev.ID) != 0 {
			t.Fatalf("err = %v, inbox rows %d", err, inboxRows(ev.ID))
		}
		var side int
		_ = o.pool.QueryRow(ctx, "SELECT count(*) FROM inbox WHERE type = 'side'").Scan(&side)
		if side != 0 {
			t.Fatal("apply's own write survived the rollback")
		}
		ok, err := inbox.Process(ctx, o.pool, o.clock, ev, func(context.Context, pgx.Tx) error { return nil })
		if err != nil || !ok || inboxRows(ev.ID) != 1 {
			t.Fatalf("retry = %v, %v, rows %d", ok, err, inboxRows(ev.ID))
		}
	})

	t.Run("unknown origin and clock drift are rejected", func(t *testing.T) {
		ev := remote
		for _, origin := range []string{"node-z", "node-a"} {
			ev.ID, ev.Origin = uuid.New(), origin
			if _, err := inbox.Process(ctx, o.pool, o.clock, ev, func(context.Context, pgx.Tx) error { return nil }); !errors.Is(err, inbox.ErrUnknownOrigin) {
				t.Fatalf("origin %s: err = %v, want ErrUnknownOrigin", origin, err)
			}
		}
		ev.Origin, ev.HLC = "node-b", hlc.Pack(time.Now().Add(time.Hour), 0)
		if _, err := inbox.Process(ctx, o.pool, o.clock, ev, func(context.Context, pgx.Tx) error { return nil }); !errors.Is(err, hlc.ErrDrift) {
			t.Fatalf("drift err = %v", err)
		}
		if inboxRows(ev.ID) != 0 {
			t.Fatal("rejected event left an inbox row")
		}
	})
}

func TestHLCSeededFromDatabase(t *testing.T) {
	o := setupOutbox(t)
	ctx := context.Background()
	future := time.Now().Add(2 * time.Hour)
	outMax, inMax := hlc.Pack(future, 5), hlc.Pack(future.Add(time.Minute), 9)
	if _, err := o.pool.Exec(ctx, `INSERT INTO outbox (event_id, aggregate, aggregate_id, version, hlc, type, data)
		VALUES ($1, 'node', $1, 1, $2, 'ping', '{}')`, uuid.New(), outMax); err != nil {
		t.Fatal(err)
	}
	clock, err := outbox.SeedClock(ctx, o.pool, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if ts := clock.Now(); ts <= outMax {
		t.Fatalf("11 seeded clock issued %d, want > outbox max %d", ts, outMax)
	}
	if _, err := o.pool.Exec(ctx, `INSERT INTO inbox (event_id, origin_peer, type, hlc)
		SELECT $1, id, 'ping', $2 FROM peers WHERE node_id = 'node-b'`, uuid.New(), inMax); err != nil {
		t.Fatal(err)
	}
	clock, err = outbox.SeedClock(ctx, o.pool, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if ts := clock.Now(); ts <= inMax {
		t.Fatalf("11 seeded clock issued %d, want > inbox max %d", ts, inMax)
	}
}

func TestOutboxStatsAndRetention(t *testing.T) {
	o := setupOutbox(t)
	ctx := context.Background()
	st, err := outbox.ReadStats(ctx, o.pool, time.Now())
	if err != nil || st.Unpublished != 0 || st.OldestAgeSeconds != 0 {
		t.Fatalf("empty stats %+v, %v", st, err)
	}
	o.emit(t, "node-b")
	o.emit(t, "node-c")
	st, err = outbox.ReadStats(ctx, o.pool, time.Now().Add(90*time.Second))
	if err != nil || st.Unpublished != 2 || st.OldestAgeSeconds < 89 || st.OldestAgeSeconds > 95 {
		t.Fatalf("stats %+v, %v; want 2 unpublished, oldest about 90 s", st, err)
	}

	q := sqlc.New(o.pool)
	if _, err := o.pool.Exec(ctx, "UPDATE outbox SET published_at = now() - interval '40 days'"); err != nil {
		t.Fatal(err)
	}
	n, err := q.DeletePublishedOutboxOlderThan(ctx, sqlc.DeletePublishedOutboxOlderThanParams{Before: time.Now().Add(-30 * 24 * time.Hour), BatchSize: 1})
	if err != nil || n != 1 {
		t.Fatalf("outbox retention deleted %d, %v; want 1 (batch size)", n, err)
	}
	if _, err := o.pool.Exec(ctx, `INSERT INTO inbox (event_id, origin_peer, type, hlc, applied_at)
		SELECT $1, id, 'ping', 0, now() - interval '40 days' FROM peers WHERE node_id = 'node-b'`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	n, err = q.DeleteInboxOlderThan(ctx, sqlc.DeleteInboxOlderThanParams{Before: time.Now().Add(-30 * 24 * time.Hour), BatchSize: 100})
	if err != nil || n != 1 {
		t.Fatalf("inbox retention deleted %d, %v", n, err)
	}
}

func (o *outboxEnv) devServer(t *testing.T, enabled bool) *env {
	t.Helper()
	clock := domain.SystemClock{}
	idSvc := identity.NewService(o.db, o.db, o.db, clock, ids.UUIDv7{}, identity.Config{SessionTTL: time.Hour, Demo: true})
	platSvc := platform.NewService(o.db, o.db, o.db, clock, platform.Config{DevEndpoints: enabled, Events: o.events})
	server := &api.Server{
		Identity: identityapi.New(idSvc, clock),
		Platform: platformapi.New(platSvc, clock, func(ctx context.Context) error { return o.pool.Ping(ctx) }),
	}
	srv := httptest.NewServer(api.Handler(server, idSvc, o.db, discard))
	t.Cleanup(srv.Close)
	e := *o.env
	e.srv = srv
	return &e
}

func TestDevPing(t *testing.T) {
	o := setupOutbox(t)
	on, off := o.devServer(t, true), o.devServer(t, false)

	st, body := on.signedIn(t, admin).do("POST", "/dev/ping", map[string]string{"to": "node-b"})
	want(t, st, body, 202, "")
	id, _ := body["eventId"].(string)
	subjects, _ := body["subjects"].([]any)
	if len(subjects) != 1 || subjects[0] != "saga.node-a.to.node-b.ping" {
		t.Fatalf("subjects %v", body["subjects"])
	}
	var typ string
	if err := o.pool.QueryRow(context.Background(), "SELECT type FROM outbox WHERE event_id = $1::uuid", id).Scan(&typ); err != nil || typ != "ping" {
		t.Fatalf("outbox row for %s: %q, %v", id, typ, err)
	}
	var audited int
	_ = o.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_events WHERE action = 'pinged' AND target = 'node-b'").Scan(&audited)
	if audited != 1 {
		t.Fatalf("%d audit rows for the ping", audited)
	}

	st, body = on.client(t).do("POST", "/dev/ping", map[string]string{"to": "node-b"})
	want(t, st, body, 401, "unauthenticated")
	st, body = on.signedIn(t, nurse).do("POST", "/dev/ping", map[string]string{"to": "node-b"})
	want(t, st, body, 403, "forbidden")
	st, body = off.signedIn(t, admin).do("POST", "/dev/ping", map[string]string{"to": "node-b"})
	want(t, st, body, 404, "not_found")
	st, body = on.signedIn(t, admin).do("POST", "/dev/ping", `{"to":`)
	want(t, st, body, 400, "invalid")
	for _, to := range []string{"node-z", "node-a", ""} {
		st, body = on.signedIn(t, admin).do("POST", "/dev/ping", map[string]string{"to": to})
		want(t, st, body, 422, "validation")
	}
	if total, _ := o.outboxRows(t); total != 1 {
		t.Fatalf("%d outbox rows, want only the accepted ping", total)
	}
}
