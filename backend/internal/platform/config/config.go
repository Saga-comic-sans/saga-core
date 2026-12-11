// Package config loads each saga binary's configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/pkg/env"
)

// nodeIDPattern is the node id format used everywhere: config, peers, certificates.
var nodeIDPattern = regexp.MustCompile(`^node-[a-z0-9]+$`)

// Node configures cmd/node.
type Node struct {
	NodeID      string // e.g. node-a; the same id as this node's certificates
	Peers       []Peer // the other nodes, from PEERS (PD later)
	DatabaseURL string
	NATSURL     string // local NATS server
	HTTPAddr    string
	LogLevel    string
	Demo        bool          // SAGA_DEMO=1: demo seeding, /dev/reset, invite codes in responses
	SessionTTL  time.Duration // sliding session expiry
	FilesDir    string        // where patient file attachments are stored (a volume per node)
}

// Peer is another node of the network and how to reach it.
type Peer struct {
	NodeID   string // node-b
	GRPCAddr string // grpc.node-b.saga:9090
	NATSURL  string // nats://nats.node-b.saga:4222
}

// LoadNode reads Node config from the environment.
func LoadNode() (Node, error) {
	var r env.Reader
	c := Node{
		NodeID:      r.Required("NODE_ID"),
		DatabaseURL: r.Required("DATABASE_URL"),
		NATSURL:     r.Required("NATS_URL"),
		HTTPAddr:    r.String("HTTP_ADDR", ":8080"),
		LogLevel:    r.String("LOG_LEVEL", "info"),
		Demo:        r.Bool("SAGA_DEMO", false),
		SessionTTL:  r.Duration("SESSION_TTL", 12*time.Hour),
		FilesDir:    r.String("FILES_DIR", "./.data/files"),
	}
	peers := r.String("PEERS", "")
	if err := r.Err(); err != nil {
		return Node{}, fmt.Errorf("node config: %w", err)
	}
	if !nodeIDPattern.MatchString(c.NodeID) {
		return Node{}, fmt.Errorf("node config: NODE_ID %q does not match %s", c.NodeID, nodeIDPattern)
	}
	var err error
	if c.Peers, err = ParsePeers(peers, c.NodeID); err != nil {
		return Node{}, fmt.Errorf("node config: PEERS: %w", err)
	}
	return c, nil
}

// ParsePeers reads PEERS: comma-separated entries
// "<node>=<grpc host:port>|<nats url>", e.g.
// "node-b=grpc.node-b.saga:9090|nats://nats.node-b.saga:4222,node-c=...".
// self may not be listed, and a node may appear only once. Empty means no peers.
func ParsePeers(s, self string) ([]Peer, error) {
	var peers []Peer
	seen := map[string]bool{}
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		id, addrs, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("%q: want <node>=<grpc host:port>|<nats url>", entry)
		}
		grpcAddr, natsURL, ok := strings.Cut(addrs, "|")
		if !ok {
			return nil, fmt.Errorf("%q: want <node>=<grpc host:port>|<nats url>", entry)
		}
		p := Peer{NodeID: strings.TrimSpace(id), GRPCAddr: strings.TrimSpace(grpcAddr), NATSURL: strings.TrimSpace(natsURL)}
		switch {
		case !nodeIDPattern.MatchString(p.NodeID):
			return nil, fmt.Errorf("%q: node id does not match %s", p.NodeID, nodeIDPattern)
		case p.NodeID == self:
			return nil, fmt.Errorf("%q: a node does not list itself", p.NodeID)
		case seen[p.NodeID]:
			return nil, fmt.Errorf("%q: listed twice", p.NodeID)
		}
		if err := checkHostPort(p.GRPCAddr); err != nil {
			return nil, fmt.Errorf("%s: gRPC address: %w", p.NodeID, err)
		}
		if err := checkNATSURL(p.NATSURL); err != nil {
			return nil, fmt.Errorf("%s: NATS URL: %w", p.NodeID, err)
		}
		seen[p.NodeID] = true
		peers = append(peers, p)
	}
	return peers, nil
}

func checkHostPort(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%q: %w", addr, err)
	}
	if host == "" {
		return fmt.Errorf("%q: missing host", addr)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("%q: invalid port", addr)
	}
	return nil
}

func checkNATSURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%q: %w", raw, err)
	}
	if u.Scheme != "nats" && u.Scheme != "tls" {
		return fmt.Errorf("%q: scheme must be nats or tls", raw)
	}
	if u.Host == "" {
		return errors.New("missing host in " + strconv.Quote(raw))
	}
	return checkHostPort(u.Host)
}
