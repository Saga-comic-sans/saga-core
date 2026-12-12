package natsio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/hikiuzrx/saga/internal/node/inbox"
	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/internal/platform/hlc"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/pkg/json"
)

type Handler func(ctx context.Context, tx pgx.Tx, e outbox.Event) error

type Handlers map[string]Handler

func PingHandler(logger *slog.Logger) Handler {
	return func(_ context.Context, _ pgx.Tx, e outbox.Event) error {
		logger.Info("ping received", "event_id", e.ID, "origin", e.Origin, "to", []string(e.To))
		return nil
	}
}

type DeadLetter struct {
	Origin     string
	Subject    string
	StreamSeq  uint64
	Deliveries int
	Reason     string
	Data       []byte
}

type DeadLetters interface {
	RecordDeadLetter(ctx context.Context, d DeadLetter) error
}

type ConsumerConfig struct {
	Self        string
	Peer        string
	URL         string
	TLS         TLSFiles
	DB          inbox.Beginner
	Clock       *hlc.Clock
	Handlers    Handlers
	DeadLetters DeadLetters
	Logger      *slog.Logger
	Revocation  mtls.RevocationChecker

	Batch          int
	FetchWait      time.Duration
	MaxPoison      int
	ProcessTimeout time.Duration
}

type PeerConsumer struct {
	cfg  ConsumerConfig
	log  *slog.Logger
	conn atomic.Pointer[nats.Conn]
}

func NewPeerConsumer(cfg ConsumerConfig) *PeerConsumer {
	if cfg.Batch <= 0 {
		cfg.Batch = 50
	}
	if cfg.FetchWait <= 0 {
		cfg.FetchWait = 5 * time.Second
	}
	if cfg.MaxPoison <= 0 {
		cfg.MaxPoison = 5
	}
	if cfg.ProcessTimeout <= 0 {
		cfg.ProcessTimeout = 30 * time.Second
	}
	return &PeerConsumer{cfg: cfg, log: cfg.Logger.With("peer", cfg.Peer)}
}

func (c *PeerConsumer) Peer() string { return c.cfg.Peer }

func (c *PeerConsumer) Connected() bool {
	nc := c.conn.Load()
	return nc != nil && nc.IsConnected()
}

func (c *PeerConsumer) Run(ctx context.Context) {
	var opts []mtls.Option
	if c.cfg.Revocation != nil {
		opts = append(opts, mtls.WithRevocation(c.cfg.Revocation))
	}
	nc, err := Connect(c.cfg.URL, ServerName(c.cfg.Peer), c.cfg.TLS, "saga-"+c.cfg.Self+"-from-"+c.cfg.Peer, c.log, opts...)
	if err != nil {
		c.log.Error("peer consumer not started", "err", err)
		return
	}
	c.conn.Store(nc)
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		c.log.Error("peer consumer not started", "err", err)
		return
	}
	stream, durable := StreamName(c.cfg.Peer), ConsumerName(c.cfg.Self)
	wait := time.Second
	for ctx.Err() == nil {
		if err := c.fetch(ctx, js, stream, durable); err != nil {
			if ctx.Err() != nil {
				return
			}
			c.log.Debug("peer fetch failed", "err", err, "retry_in", wait)
			if !sleep(ctx, wait) {
				return
			}
			wait = min(wait*2, 30*time.Second)
			continue
		}
		wait = time.Second
	}
}

func (c *PeerConsumer) fetch(ctx context.Context, js jetstream.JetStream, stream, durable string) error {
	cons, err := js.Consumer(ctx, stream, durable)
	if err != nil {
		return fmt.Errorf("consumer %s on %s: %w", durable, stream, err)
	}
	for ctx.Err() == nil {
		batch, err := cons.Fetch(c.cfg.Batch, jetstream.FetchMaxWait(c.cfg.FetchWait))
		if err != nil {
			return err
		}
		for msg := range batch.Messages() {
			c.handle(ctx, msg)
		}
		if err := batch.Error(); err != nil && !errors.Is(err, nats.ErrTimeout) {
			return err
		}
	}
	return nil
}

func (c *PeerConsumer) handle(ctx context.Context, msg jetstream.Msg) {
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.cfg.ProcessTimeout)
	defer cancel()
	md, err := msg.Metadata()
	if err != nil {
		c.log.Warn("message without metadata", "subject", msg.Subject(), "err", err)
		_ = msg.Term()
		return
	}
	e, err := c.decode(msg.Data())
	if err != nil {
		c.poison(pctx, msg, md, err)
		return
	}
	h, ok := c.cfg.Handlers[e.Type]
	if !ok {
		c.poison(pctx, msg, md, fmt.Errorf("no handler for type %q", e.Type))
		return
	}
	processed, err := inbox.Process(pctx, c.cfg.DB, c.cfg.Clock, e, func(ctx context.Context, tx pgx.Tx) error {
		return h(ctx, tx, e)
	})
	if err != nil {
		if errors.Is(err, inbox.ErrUnknownOrigin) || errors.Is(err, hlc.ErrDrift) {
			c.poison(pctx, msg, md, err)
			return
		}
		c.log.Warn("processing failed, will retry", "event_id", e.ID, "err", err)
		_ = msg.NakWithDelay(redeliveryDelay(md.NumDelivered))
		return
	}
	if err := msg.DoubleAck(pctx); err != nil {
		c.log.Warn("ack failed; the redelivery will be a duplicate", "event_id", e.ID, "err", err)
		return
	}
	c.log.Debug("message processed", "event_id", e.ID, "type", e.Type, "new", processed)
}

func (c *PeerConsumer) decode(data []byte) (outbox.Event, error) {
	var e outbox.Event
	if err := json.Unmarshal(data, &e); err != nil {
		return e, fmt.Errorf("invalid envelope: %w", err)
	}
	switch {
	case e.ID.Version() != 7:
		return e, errors.New("invalid envelope: event_id is not a UUIDv7")
	case e.Type == "":
		return e, errors.New("invalid envelope: missing type")
	case e.Origin != c.cfg.Peer:
		return e, fmt.Errorf("invalid envelope: origin %q on %s's stream", e.Origin, c.cfg.Peer)
	case !e.To.Broadcast() && !slices.Contains(e.To, c.cfg.Self):
		return e, fmt.Errorf("invalid envelope: not addressed to %s", c.cfg.Self)
	}
	return e, nil
}

func (c *PeerConsumer) poison(ctx context.Context, msg jetstream.Msg, md *jetstream.MsgMetadata, reason error) {
	if int(md.NumDelivered) < c.cfg.MaxPoison {
		c.log.Warn("bad message, will retry", "subject", msg.Subject(), "deliveries", md.NumDelivered, "err", reason)
		_ = msg.NakWithDelay(redeliveryDelay(md.NumDelivered))
		return
	}
	d := DeadLetter{
		Origin: c.cfg.Peer, Subject: msg.Subject(), StreamSeq: md.Sequence.Stream,
		Deliveries: int(md.NumDelivered), Reason: reason.Error(), Data: msg.Data(),
	}
	if err := c.cfg.DeadLetters.RecordDeadLetter(ctx, d); err != nil {
		c.log.Error("dead letter not recorded, will retry", "err", err)
		_ = msg.NakWithDelay(redeliveryDelay(md.NumDelivered))
		return
	}
	c.log.Error("message terminated after redeliveries", "subject", msg.Subject(), "deliveries", md.NumDelivered, "err", reason)
	_ = msg.Term()
}

func redeliveryDelay(delivered uint64) time.Duration {
	d := time.Duration(delivered) * 500 * time.Millisecond
	return min(max(d, 500*time.Millisecond), 10*time.Second)
}
