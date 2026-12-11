//go:build chaos

package chaos

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/hikiuzrx/saga/internal/node/natsio"
)

// 1. All nodes healthy, each sees both peers reachable.
func TestHealthy(t *testing.T) {
	waitHealthy(t)
}

// 2. A targeted ping reaches only its target, once.
func TestPingTargeted(t *testing.T) {
	waitHealthy(t)
	b, c := db(t, "node-b"), db(t, "node-c")
	id := ping(t, adminClient(t, "node-a"), "node-b")
	eventually(t, 15*time.Second, "node-b processes the ping", func() bool { return inboxCount(t, b, id) == 1 })
	time.Sleep(3 * time.Second)
	mustf(t, inboxCount(t, b, id) == 1, "node-b processed the ping %d times", inboxCount(t, b, id))
	mustf(t, inboxCount(t, c, id) == 0, "node-c saw a ping addressed to node-b")
}

// 3. A broadcast reaches every peer, once each.
func TestPingAll(t *testing.T) {
	waitHealthy(t)
	b, c := db(t, "node-b"), db(t, "node-c")
	id := ping(t, adminClient(t, "node-a"), "all")
	eventually(t, 15*time.Second, "node-b and node-c process the broadcast", func() bool {
		return inboxCount(t, b, id) == 1 && inboxCount(t, c, id) == 1
	})
}

// 4–6. A peer's identity is limited to its own consumer on another node's server.
func TestPeerPermissions(t *testing.T) {
	waitHealthy(t)
	nc, errs := connect(t, "node-a", grpcFiles("node-b"))
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := js.Consumer(ctx, "OUT_NODE_A", "to-node-b"); err != nil {
		t.Fatalf("node-b cannot read its own consumer on nats-a: %v", err)
	}

	t.Run("4 fetch from another peer's consumer", func(t *testing.T) {
		if _, err := js.Consumer(ctx, "OUT_NODE_A", "to-node-c"); err == nil {
			t.Fatal("node-b read to-node-c on nats-a")
		}
		sub, err := nc.SubscribeSync(nats.NewInbox())
		if err != nil {
			t.Fatal(err)
		}
		if err := nc.PublishRequest("$JS.API.CONSUMER.MSG.NEXT.OUT_NODE_A.to-node-c", sub.Subject, []byte(`{"batch":1,"no_wait":true}`)); err != nil {
			t.Fatal(err)
		}
		if _, err := sub.NextMsg(2 * time.Second); err == nil {
			t.Fatal("node-b got a reply fetching to-node-c")
		}
		expectViolation(t, errs, "MSG.NEXT.OUT_NODE_A.to-node-c")
	})

	t.Run("5 publish into the stream", func(t *testing.T) {
		before := streamLast(t)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err := js.Publish(ctx, "saga.node-a.to.node-b.ping", []byte(`{}`))
		denied(t, err, errs, "saga.node-a.to.node-b.ping")
		mustf(t, streamLast(t) == before, "OUT_NODE_A grew after a denied publish")
	})

	t.Run("6 create a consumer", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err := js.CreateOrUpdateConsumer(ctx, "OUT_NODE_A", jetstream.ConsumerConfig{Durable: "intruder", AckPolicy: jetstream.AckExplicitPolicy})
		denied(t, err, errs, "CONSUMER.CREATE")
	})
}

// 7. No client certificate, no connection.
func TestNoClientCert(t *testing.T) {
	waitHealthy(t)
	rootPEM, err := os.ReadFile(grpcFiles("node-b").Root)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(rootPEM)
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "nats.node-a.saga"}
	nc, err := nats.Connect(nodes["node-a"].nats, nats.Secure(cfg), nats.Timeout(5*time.Second), nats.MaxReconnects(0))
	if err == nil {
		defer nc.Close()
		if err := nc.Flush(); err == nil {
			t.Fatal("connected to nats-a without a client certificate")
		}
	}
}

// 8. A cut pair link: the sender keeps publishing locally, the message waits, then arrives once.
func TestCutAndLink(t *testing.T) {
	waitHealthy(t)
	a, b := adminClient(t, "node-a"), db(t, "node-b")
	cut(t, "a", "b")
	linked := false
	t.Cleanup(func() {
		if !linked {
			link(t, "a", "b")
		}
	})
	eventually(t, 30*time.Second, "node-a sees node-b unreachable", func() bool { return peerNATS(healthz(t, "node-a"), "node-b") != "ok" })

	id := ping(t, a, "node-b")
	eventually(t, 10*time.Second, "node-a's relay publishes locally", func() bool {
		return outboxStat(healthz(t, "node-a"), "unpublished") == 0
	})
	time.Sleep(3 * time.Second)
	mustf(t, inboxCount(t, b, id) == 0, "node-b got the ping through a cut link")

	link(t, "a", "b")
	linked = true
	eventually(t, 60*time.Second, "node-b processes the waiting ping", func() bool { return inboxCount(t, b, id) == 1 })
	time.Sleep(2 * time.Second)
	mustf(t, inboxCount(t, b, id) == 1, "processed %d times", inboxCount(t, b, id))
}

// 9. Restarting the receiver mid-stream loses nothing and processes nothing twice.
func TestRestartReceiver(t *testing.T) {
	waitHealthy(t)
	a, b := adminClient(t, "node-a"), db(t, "node-b")
	deadBefore := count(t, b, "SELECT count(*) FROM dead_letters")
	const n = 60
	ids := make([]string, 0, n)
	for i := range n {
		ids = append(ids, ping(t, a, "node-b"))
		if i == n/3 {
			docker(t, "restart", "-t", "2", "saga-node-b")
		}
	}
	eventually(t, 120*time.Second, "node-b processes every ping after its restart", func() bool {
		return count(t, b, "SELECT count(*) FROM inbox WHERE event_id = ANY($1::uuid[])", ids) == n
	})
	mustf(t, count(t, b, "SELECT count(*) FROM dead_letters") == deadBefore, "dead letters after a restart")
	waitHealthy(t)
}

// 10. With its NATS down a node keeps accepting writes; the relay drains in order when it is back.
func TestLocalNATSDown(t *testing.T) {
	waitHealthy(t)
	a, b := adminClient(t, "node-a"), db(t, "node-b")
	docker(t, "stop", "-t", "2", "saga-nats-a")
	started := false
	t.Cleanup(func() {
		if !started {
			docker(t, "start", "saga-nats-a")
		}
	})
	var ids []string
	for range 5 {
		ids = append(ids, ping(t, a, "node-b"))
		time.Sleep(300 * time.Millisecond)
	}
	h := healthz(t, "node-a")
	mustf(t, outboxStat(h, "unpublished") >= 5, "outbox did not grow while NATS was down: %v", h["outbox"])
	time.Sleep(2 * time.Second)
	mustf(t, outboxStat(healthz(t, "node-a"), "oldest_age_seconds") >= 2, "oldest_age_seconds did not rise")

	docker(t, "start", "saga-nats-a")
	started = true
	eventually(t, 90*time.Second, "node-a's relay drains the outbox", func() bool {
		return outboxStat(healthz(t, "node-a"), "unpublished") == 0
	})
	eventually(t, 60*time.Second, "node-b processes the queued pings", func() bool {
		return count(t, b, "SELECT count(*) FROM inbox WHERE event_id = ANY($1::uuid[])", ids) == len(ids)
	})
	rows, err := b.Query(context.Background(), "SELECT event_id::text FROM inbox WHERE event_id = ANY($1::uuid[]) ORDER BY applied_at, hlc", ids)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	mustf(t, strings.Join(got, ",") == strings.Join(ids, ","), "applied out of order:\n got %v\nwant %v", got, ids)
}

// 11. A poison message is terminated after a few redeliveries and recorded; later messages still flow.
func TestPoisonMessage(t *testing.T) {
	waitHealthy(t)
	b := db(t, "node-b")
	nc, _ := connect(t, "node-a", grpcFiles("node-a"))
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	before := count(t, b, "SELECT count(*) FROM dead_letters")
	if _, err := js.Publish(ctx, "saga.node-a.to.node-b.ping", []byte(`{not an envelope`)); err != nil {
		t.Fatal(err)
	}
	id := ping(t, adminClient(t, "node-a"), "node-b")
	eventually(t, 15*time.Second, "a later valid message is processed", func() bool { return inboxCount(t, b, id) == 1 })
	eventually(t, 60*time.Second, "the poison message is recorded as failed", func() bool {
		return count(t, b, "SELECT count(*) FROM dead_letters") == before+1
	})
	mustf(t, count(t, b, "SELECT count(*) FROM dead_letters WHERE deliveries >= 5 AND reason LIKE 'invalid envelope%'") >= 1, "dead letter without its deliveries or reason")
	eventually(t, 30*time.Second, "node-a's to-node-b consumer has nothing pending", func() bool {
		h := healthz(t, "node-a")
		n, _ := h["nats"].(map[string]any)
		ps, _ := n["peers"].(map[string]any)
		p, _ := ps["node-b"].(map[string]any)
		v, _ := p["pending"].(float64)
		return v == 0
	})
}

func streamLast(t *testing.T) uint64 {
	t.Helper()
	nc, _ := connect(t, "node-a", grpcFiles("node-a"))
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := js.Stream(ctx, natsio.StreamName("node-a"))
	if err != nil {
		t.Fatal(err)
	}
	return s.CachedInfo().State.LastSeq
}

// denied passes when err is a permissions violation, or the server reported one
// asynchronously for subject; any other outcome (including success) fails.
func denied(t *testing.T, err error, errs chan error, subject string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s was allowed", subject)
	}
	if errors.Is(err, nats.ErrPermissionViolation) || strings.Contains(strings.ToLower(err.Error()), "permissions violation") {
		return
	}
	t.Logf("call failed with %v; looking for the server's violation report", err)
	expectViolation(t, errs, subject)
}

func expectViolation(t *testing.T, errs chan error, subject string) {
	t.Helper()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case err := <-errs:
			if errors.Is(err, nats.ErrPermissionViolation) || strings.Contains(strings.ToLower(err.Error()), "permissions violation") {
				if strings.Contains(err.Error(), subject) || subject == "" {
					return
				}
			}
		case <-timeout:
			t.Fatalf("no permissions violation reported for %s", subject)
		}
	}
}
