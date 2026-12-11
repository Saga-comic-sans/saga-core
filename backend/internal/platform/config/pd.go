package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/pkg/env"
)

type PD struct {
	NodeID        string
	DataDir       string
	Addr          string
	HTTPAddr      string
	LogLevel      string
	InitialPeers  []PDPeer
	Tick          time.Duration
	HeartbeatTick int
	ElectionTick  int
	SnapshotCount int
	TLSCertFile   string
	TLSKeyFile    string
	TLSRootFile   string
}

type PDPeer struct {
	NodeID string
	Addr   string
}

func LoadPD() (PD, error) {
	var r env.Reader
	c := PD{
		NodeID:        r.Required("PD_ID"),
		DataDir:       r.Required("PD_DATA_DIR"),
		Addr:          r.String("PD_ADDR", ":7000"),
		HTTPAddr:      r.String("HTTP_ADDR", ":7080"),
		LogLevel:      r.String("LOG_LEVEL", "info"),
		Tick:          r.Duration("PD_TICK", 100*time.Millisecond),
		HeartbeatTick: r.Int("PD_HEARTBEAT_TICK", 3),
		ElectionTick:  r.Int("PD_ELECTION_TICK", 30),
		SnapshotCount: r.Int("PD_SNAPSHOT_COUNT", 10000),
		TLSCertFile:   r.Required("TLS_CERT_FILE"),
		TLSKeyFile:    r.Required("TLS_KEY_FILE"),
		TLSRootFile:   r.Required("TLS_ROOT_FILE"),
	}
	peers := r.Required("PD_INITIAL_PEERS")
	if err := r.Err(); err != nil {
		return PD{}, fmt.Errorf("pd config: %w", err)
	}
	if !nodeIDPattern.MatchString(c.NodeID) {
		return PD{}, fmt.Errorf("pd config: PD_ID %q does not match %s", c.NodeID, nodeIDPattern)
	}
	if c.ElectionTick <= c.HeartbeatTick || c.HeartbeatTick < 1 || c.Tick <= 0 || c.SnapshotCount < 1 {
		return PD{}, fmt.Errorf("pd config: need PD_TICK > 0, PD_HEARTBEAT_TICK >= 1, PD_ELECTION_TICK > PD_HEARTBEAT_TICK, PD_SNAPSHOT_COUNT >= 1")
	}
	var err error
	if c.InitialPeers, err = ParsePDPeers(peers, c.NodeID); err != nil {
		return PD{}, fmt.Errorf("pd config: PD_INITIAL_PEERS: %w", err)
	}
	return c, nil
}

func ParsePDPeers(s, self string) ([]PDPeer, error) {
	var out []PDPeer
	seen := map[string]bool{}
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		id, addr, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("%q: want <node>=<host:port>", entry)
		}
		p := PDPeer{NodeID: strings.TrimSpace(id), Addr: strings.TrimSpace(addr)}
		if !nodeIDPattern.MatchString(p.NodeID) {
			return nil, fmt.Errorf("%q: node id does not match %s", p.NodeID, nodeIDPattern)
		}
		if seen[p.NodeID] {
			return nil, fmt.Errorf("%q: listed twice", p.NodeID)
		}
		if err := checkHostPort(p.Addr); err != nil {
			return nil, fmt.Errorf("%s: %w", p.NodeID, err)
		}
		seen[p.NodeID] = true
		out = append(out, p)
	}
	if !seen[self] {
		return nil, fmt.Errorf("must include this node (%s)", self)
	}
	if len(out) < 3 {
		return nil, fmt.Errorf("need at least 3 members, got %d", len(out))
	}
	return out, nil
}
