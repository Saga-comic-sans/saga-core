package natsio

import (
	"context"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type PeerStatus struct {
	NATS    string  `json:"nats"`
	Pending *uint64 `json:"pending"`
}

type Status struct {
	Local  string                `json:"local"`
	Stream string                `json:"stream"`
	Peers  map[string]PeerStatus `json:"peers"`
}

func (s Status) OK() bool { return s.Local == "ok" && s.Stream == "ok" }

func ReadStatus(ctx context.Context, nc *nats.Conn, js jetstream.JetStream, self string, consumers []*PeerConsumer) Status {
	st := Status{Local: "ok", Stream: "ok", Peers: map[string]PeerStatus{}}
	if !nc.IsConnected() {
		st.Local = nc.Status().String()
		st.Stream = "unknown"
	} else if _, err := js.Stream(ctx, StreamName(self)); err != nil {
		st.Stream = "missing"
	}
	for _, c := range consumers {
		ps := PeerStatus{NATS: "unreachable"}
		if c.Connected() {
			ps.NATS = "ok"
		}
		if st.Local == "ok" {
			if info, err := js.Consumer(ctx, StreamName(self), ConsumerName(c.Peer())); err == nil {
				ci := info.CachedInfo()
				n := ci.NumPending + uint64(ci.NumAckPending)
				ps.Pending = &n
			}
		}
		st.Peers[c.Peer()] = ps
	}
	return st
}
