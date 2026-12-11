package natsio

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/pkg/json"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func TestNames(t *testing.T) {
	t.Parallel()
	if got := StreamName("node-a"); got != "OUT_NODE_A" {
		t.Fatalf("StreamName = %q", got)
	}
	if got := StreamName("node-x12"); got != "OUT_NODE_X12" {
		t.Fatalf("StreamName = %q", got)
	}
	if got := ConsumerName("node-b"); got != "to-node-b" {
		t.Fatalf("ConsumerName = %q", got)
	}
}

func TestStreamAndConsumerConfig(t *testing.T) {
	t.Parallel()
	s := StreamConfig("node-a")
	if s.Name != "OUT_NODE_A" || len(s.Subjects) != 1 || s.Subjects[0] != "saga.node-a.>" ||
		s.Storage != jetstream.FileStorage || s.Retention != jetstream.LimitsPolicy ||
		s.MaxAge != 30*24*time.Hour || s.Duplicates != 2*time.Minute {
		t.Fatalf("stream config = %+v", s)
	}
	c := DurableConfig("node-a", "node-b")
	want := []string{"saga.node-a.to.node-b.>", "saga.node-a.to.all.>"}
	if c.Durable != "to-node-b" || strings.Join(c.FilterSubjects, ",") != strings.Join(want, ",") ||
		c.AckPolicy != jetstream.AckExplicitPolicy || c.MaxDeliver != -1 || c.AckWait != 30*time.Second {
		t.Fatalf("consumer config = %+v", c)
	}
}

func TestDecode(t *testing.T) {
	t.Parallel()
	c := NewPeerConsumer(ConsumerConfig{Self: "node-b", Peer: "node-a", Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	envelope := func(mut func(*outbox.Event)) []byte {
		e := outbox.Event{ID: uuid.New(), Origin: "node-a", To: outbox.Targets{"node-b"}, Type: "ping", SchemaVersion: 1, OccurredAt: time.Now()}
		if mut != nil {
			mut(&e)
		}
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	tests := []struct {
		name    string
		data    []byte
		wantErr string
	}{
		{"addressed to self", envelope(nil), ""},
		{"broadcast", envelope(func(e *outbox.Event) { e.To = outbox.Targets{outbox.All} }), ""},
		{"one of several targets", envelope(func(e *outbox.Event) { e.To = outbox.Targets{"node-c", "node-b"} }), ""},
		{"not json", []byte("{nope"), "invalid envelope"},
		{"other origin", envelope(func(e *outbox.Event) { e.Origin = "node-c" }), "origin"},
		{"not for this node", envelope(func(e *outbox.Event) { e.To = outbox.Targets{"node-c"} }), "not addressed"},
		{"missing type", envelope(func(e *outbox.Event) { e.Type = "" }), "missing type"},
		{"id not v7", envelope(func(e *outbox.Event) { e.ID = uuid.UUID{1, 2, 3} }), "UUIDv7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := c.decode(tt.data)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestRedeliveryDelay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		delivered uint64
		want      time.Duration
	}{
		{0, 500 * time.Millisecond},
		{1, 500 * time.Millisecond},
		{4, 2 * time.Second},
		{1000, 10 * time.Second},
	}
	for _, tt := range tests {
		if got := redeliveryDelay(tt.delivered); got != tt.want {
			t.Fatalf("redeliveryDelay(%d) = %v, want %v", tt.delivered, got, tt.want)
		}
	}
}
