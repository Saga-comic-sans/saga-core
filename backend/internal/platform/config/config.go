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

var nodeIDPattern = regexp.MustCompile(`^node-[a-z0-9]+$`)

type Node struct {
	NodeID       string
	Peers        []Peer
	StaticPeers  bool
	PDAddr       string
	ClusterCache string
	NATSUsers    string
	Reconcile    time.Duration
	StreamMaxAge time.Duration
	RetentionChk time.Duration
	DatabaseURL  string
	NATSURL      string
	TLSCertFile  string
	TLSKeyFile   string
	TLSRootFile  string
	HTTPAddr     string
	LogLevel     string
	Demo         bool
	DevEndpoints bool
	SessionTTL   time.Duration
	FilesDir     string

	SurveillanceInterval time.Duration

	GridAPIKey       string
	GridBaseURL      string
	GridModel        string
	AssistantTimeout time.Duration

	// Federated learning: the Docker host (a socket proxy) that runs trainer
	// jobs, the trainer image, the jobs volume shared with the trainer and
	// where this process sees it, the per-job timeout and the engine tick.
	FLDockerHost     string
	FLTrainerImage   string
	FLJobsVolume     string
	FLJobsDir        string
	FLTrainerTimeout time.Duration
	FLInterval       time.Duration
}

type Peer struct {
	NodeID   string
	GRPCAddr string
	NATSURL  string
}

func LoadNode() (Node, error) {
	var r env.Reader
	c := Node{
		NodeID:       r.Required("NODE_ID"),
		DatabaseURL:  r.Required("DATABASE_URL"),
		NATSURL:      r.Required("NATS_URL"),
		TLSCertFile:  r.Required("TLS_CERT_FILE"),
		TLSKeyFile:   r.Required("TLS_KEY_FILE"),
		TLSRootFile:  r.Required("TLS_ROOT_FILE"),
		HTTPAddr:     r.String("HTTP_ADDR", ":8080"),
		LogLevel:     r.String("LOG_LEVEL", "info"),
		Demo:         r.Bool("SAGA_DEMO", false),
		DevEndpoints: r.Bool("DEV_ENDPOINTS", false),
		SessionTTL:   r.Duration("SESSION_TTL", 12*time.Hour),
		FilesDir:     r.String("FILES_DIR", "./.data/files"),

		SurveillanceInterval: r.Duration("SURVEILLANCE_INTERVAL", 15*time.Minute),
		GridAPIKey:           r.String("GRID_API_KEY", ""),
		GridBaseURL:          r.String("GRID_BASE_URL", "https://app.ai-grid.io/v1"),
		GridModel:            r.String("GRID_MODEL", "Qwen/Qwen3.8-27B"),
		AssistantTimeout:     r.Duration("ASSISTANT_TIMEOUT", 90*time.Second),

		FLDockerHost:     r.String("FL_DOCKER_HOST", ""),
		FLTrainerImage:   r.String("FL_TRAINER_IMAGE", "saga/trainer:dev"),
		FLJobsVolume:     r.String("FL_JOBS_VOLUME", ""),
		FLJobsDir:        r.String("FL_JOBS_DIR", "/data/fl"),
		FLTrainerTimeout: r.Duration("FL_TRAINER_TIMEOUT", 5*time.Minute),
		FLInterval:       r.Duration("FL_INTERVAL", 5*time.Second),
	}
	c.StaticPeers = r.Bool("PEERS_STATIC", false)
	c.PDAddr = r.String("PD_ADDR", "")
	c.ClusterCache = r.String("CLUSTER_CACHE", "/var/lib/saga/cluster/members.json")
	c.NATSUsers = r.String("NATS_USERS_FILE", "")
	c.Reconcile = r.Duration("RECONCILE_INTERVAL", 15*time.Second)
	c.StreamMaxAge = r.Duration("STREAM_MAX_AGE", 30*24*time.Hour)
	c.RetentionChk = r.Duration("RETENTION_CHECK_INTERVAL", time.Minute)
	peers := r.String("PEERS", "")
	if err := r.Err(); err != nil {
		return Node{}, fmt.Errorf("node config: %w", err)
	}
	if !nodeIDPattern.MatchString(c.NodeID) {
		return Node{}, fmt.Errorf("node config: NODE_ID %q does not match %s", c.NodeID, nodeIDPattern)
	}
	if c.FLTrainerTimeout <= 0 || c.FLInterval <= 0 {
		return Node{}, errors.New("node config: FL_TRAINER_TIMEOUT and FL_INTERVAL must be positive")
	}
	if peers != "" && !c.StaticPeers {
		return Node{}, errors.New("node config: PEERS is dev and test only and needs PEERS_STATIC=true; membership comes from PD")
	}
	if c.StaticPeers {
		var err error
		if c.Peers, err = ParsePeers(peers, c.NodeID); err != nil {
			return Node{}, fmt.Errorf("node config: PEERS: %w", err)
		}
		return c, nil
	}
	if c.PDAddr == "" {
		c.PDAddr = "pd." + c.NodeID + ".saga:7000"
	}
	if err := checkHostPort(c.PDAddr); err != nil {
		return Node{}, fmt.Errorf("node config: PD_ADDR: %w", err)
	}
	if c.Reconcile <= 0 {
		return Node{}, errors.New("node config: RECONCILE_INTERVAL must be positive")
	}
	return c, nil
}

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
