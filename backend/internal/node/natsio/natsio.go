package natsio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

const (
	StreamMaxAge    = 30 * 24 * time.Hour
	DuplicateWindow = 2 * time.Minute
	AckWait         = 30 * time.Second
)

func StreamName(node string) string {
	return "OUT_" + strings.ToUpper(strings.ReplaceAll(node, "-", "_"))
}

func ConsumerName(target string) string { return "to-" + target }

type TLSFiles struct{ Cert, Key, Root string }

func ServerName(node string) string { return "nats." + node + ".saga" }

func Connect(rawURL, serverName string, files TLSFiles, name string, logger *slog.Logger, opts ...mtls.Option) (*nats.Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("nats url %q: %w", rawURL, err)
	}
	tlsCfg, err := mtls.ClientConfig(files.Cert, files.Key, files.Root, serverName,
		append([]mtls.Option{mtls.WithPeerCheck(mtls.RequireService("nats"))}, opts...)...)
	if err != nil {
		return nil, err
	}
	log := logger.With("nats", u.Host)
	return nats.Connect(rawURL,
		nats.Name(name),
		nats.Secure(tlsCfg),
		nats.RetryOnFailedConnect(true),
		nats.IgnoreAuthErrorAbort(),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(time.Second),
		nats.ReconnectJitter(500*time.Millisecond, 2*time.Second),
		nats.PingInterval(5*time.Second),
		nats.MaxPingsOutstanding(3),
		nats.ConnectHandler(func(*nats.Conn) { log.Info("nats connected") }),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				log.Warn("nats disconnected", "err", err)
			}
		}),
		nats.ReconnectHandler(func(*nats.Conn) { log.Info("nats reconnected") }),
	)
}

var MaxAge = StreamMaxAge

func StreamConfig(self string) jetstream.StreamConfig {
	return jetstream.StreamConfig{
		Name:       StreamName(self),
		Subjects:   []string{"saga." + self + ".>"},
		Storage:    jetstream.FileStorage,
		Retention:  jetstream.LimitsPolicy,
		MaxAge:     MaxAge,
		Duplicates: min(DuplicateWindow, MaxAge),
	}
}

func DurableConfig(self, peer string) jetstream.ConsumerConfig {
	return jetstream.ConsumerConfig{
		Durable:        ConsumerName(peer),
		FilterSubjects: []string{"saga." + self + ".to." + peer + ".>", "saga." + self + ".to.all.>"},
		AckPolicy:      jetstream.AckExplicitPolicy,
		MaxDeliver:     -1,
		AckWait:        AckWait,
	}
}

type JSConsumers struct {
	JS   jetstream.JetStream
	Self string
}

func (c JSConsumers) List(ctx context.Context) ([]string, error) {
	st, err := c.JS.Stream(ctx, StreamName(c.Self))
	if err != nil {
		return nil, err
	}
	var out []string
	names := st.ConsumerNames(ctx)
	for n := range names.Name() {
		if peer, ok := strings.CutPrefix(n, "to-"); ok {
			out = append(out, peer)
		}
	}
	return out, names.Err()
}

func (c JSConsumers) Ensure(ctx context.Context, peer string) error {
	_, err := c.JS.CreateOrUpdateConsumer(ctx, StreamName(c.Self), DurableConfig(c.Self, peer))
	return err
}

func (c JSConsumers) Delete(ctx context.Context, peer string) error {
	err := c.JS.DeleteConsumer(ctx, StreamName(c.Self), ConsumerName(peer))
	if errors.Is(err, jetstream.ErrConsumerNotFound) {
		return nil
	}
	return err
}

func Setup(ctx context.Context, js jetstream.JetStream, self string, peers []string) error {
	if _, err := js.CreateOrUpdateStream(ctx, StreamConfig(self)); err != nil {
		return fmt.Errorf("stream %s: %w", StreamName(self), err)
	}
	for _, p := range peers {
		if _, err := js.CreateOrUpdateConsumer(ctx, StreamName(self), DurableConfig(self, p)); err != nil {
			return fmt.Errorf("consumer %s on %s: %w", ConsumerName(p), StreamName(self), err)
		}
	}
	return nil
}

func SetupUntilDone(ctx context.Context, js jetstream.JetStream, self string, peers []string, logger *slog.Logger) {
	wait := time.Second
	for {
		err := Setup(ctx, js, self, peers)
		if err == nil {
			logger.Info("jetstream ready", "stream", StreamName(self), "consumers", len(peers))
			return
		}
		logger.Warn("jetstream setup failed, retrying", "err", err, "in", wait)
		if !sleep(ctx, wait) {
			return
		}
		wait = min(wait*2, 30*time.Second)
	}
}

type Publisher struct{ JS jetstream.JetStream }

func (p Publisher) Publish(ctx context.Context, subject, msgID string, data []byte) error {
	_, err := p.PublishSeq(ctx, subject, msgID, data)
	return err
}

func (p Publisher) PublishSeq(ctx context.Context, subject, msgID string, data []byte) (uint64, error) {
	ack, err := p.JS.Publish(ctx, subject, data, jetstream.WithMsgID(msgID))
	if err != nil {
		return 0, err
	}
	return ack.Sequence, nil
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
