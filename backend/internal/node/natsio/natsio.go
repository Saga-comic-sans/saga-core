package natsio

import (
	"context"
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

func Connect(rawURL string, files TLSFiles, name string, logger *slog.Logger) (*nats.Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("nats url %q: %w", rawURL, err)
	}
	tlsCfg, err := mtls.ClientConfig(files.Cert, files.Key, files.Root, u.Hostname(),
		mtls.WithPeerCheck(mtls.RequireService("nats")))
	if err != nil {
		return nil, err
	}
	log := logger.With("nats", u.Host)
	return nats.Connect(rawURL,
		nats.Name(name),
		nats.Secure(tlsCfg),
		nats.RetryOnFailedConnect(true),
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

func StreamConfig(self string) jetstream.StreamConfig {
	return jetstream.StreamConfig{
		Name:       StreamName(self),
		Subjects:   []string{"saga." + self + ".>"},
		Storage:    jetstream.FileStorage,
		Retention:  jetstream.LimitsPolicy,
		MaxAge:     StreamMaxAge,
		Duplicates: DuplicateWindow,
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
	_, err := p.JS.Publish(ctx, subject, data, jetstream.WithMsgID(msgID))
	return err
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
