package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/pkg/env"
)

type PD struct {
	NodeID        string
	DataDir       string
	Addr          string
	AdvertiseAddr string
	HTTPAddr      string
	AdminAddr     string
	LogLevel      string
	Bootstrap     bool
	Seeds         []Seed
	JoinTimeout   time.Duration
	Tick          time.Duration
	HeartbeatTick int
	ElectionTick  int
	SnapshotCount int
	LeaseInterval time.Duration
	LeaseTTL      time.Duration
	TLSCertFile   string
	TLSKeyFile    string
	TLSRootFile   string
	GRPCAddr      string
	NATSURL       string
	BackupAddr    string
	Profile       Profile
}

type Seed struct {
	NodeID string
	Addr   string
}

type Profile struct {
	Name string
	City string
	Lat  float64
	Lng  float64
}

func LoadPD() (PD, error) {
	var r env.Reader
	c := PD{
		NodeID:        r.Required("PD_ID"),
		DataDir:       r.Required("PD_DATA_DIR"),
		Addr:          r.String("PD_ADDR", ":7000"),
		AdvertiseAddr: r.String("PD_ADVERTISE_ADDR", ""),
		HTTPAddr:      r.String("HTTP_ADDR", ":7080"),
		AdminAddr:     r.String("PD_ADMIN_ADDR", ":7443"),
		LogLevel:      r.String("LOG_LEVEL", "info"),
		Bootstrap:     r.Bool("PD_BOOTSTRAP", false),
		JoinTimeout:   r.Duration("PD_JOIN_TIMEOUT", 2*time.Minute),
		Tick:          r.Duration("PD_TICK", 100*time.Millisecond),
		HeartbeatTick: r.Int("PD_HEARTBEAT_TICK", 3),
		ElectionTick:  r.Int("PD_ELECTION_TICK", 30),
		SnapshotCount: r.Int("PD_SNAPSHOT_COUNT", 10000),
		LeaseInterval: r.Duration("PD_LEASE_INTERVAL", 10*time.Second),
		LeaseTTL:      r.Duration("PD_LEASE_TTL", 30*time.Second),
		TLSCertFile:   r.Required("TLS_CERT_FILE"),
		TLSKeyFile:    r.Required("TLS_KEY_FILE"),
		TLSRootFile:   r.Required("TLS_ROOT_FILE"),
		GRPCAddr:      r.String("PD_NODE_GRPC_ADDR", ""),
		NATSURL:       r.String("PD_NODE_NATS_URL", ""),
		BackupAddr:    r.String("PD_BACKUP_ADDR", ""),
		Profile: Profile{
			Name: r.String("PD_PROFILE_NAME", ""),
			City: r.String("PD_PROFILE_CITY", ""),
		},
	}
	seeds, seedsFile := r.String("PD_SEEDS", ""), r.String("PD_SEEDS_FILE", "")
	lat, lng := r.String("PD_PROFILE_LAT", ""), r.String("PD_PROFILE_LNG", "")
	if err := r.Err(); err != nil {
		return PD{}, fmt.Errorf("pd config: %w", err)
	}
	if !nodeIDPattern.MatchString(c.NodeID) {
		return PD{}, fmt.Errorf("pd config: PD_ID %q does not match %s", c.NodeID, nodeIDPattern)
	}
	if c.ElectionTick <= c.HeartbeatTick || c.HeartbeatTick < 1 || c.Tick <= 0 || c.SnapshotCount < 1 {
		return PD{}, fmt.Errorf("pd config: need PD_TICK > 0, PD_HEARTBEAT_TICK >= 1, PD_ELECTION_TICK > PD_HEARTBEAT_TICK, PD_SNAPSHOT_COUNT >= 1")
	}
	if c.LeaseInterval <= 0 || c.LeaseTTL <= c.LeaseInterval {
		return PD{}, fmt.Errorf("pd config: need PD_LEASE_TTL > PD_LEASE_INTERVAL > 0")
	}
	var err error
	if c.Profile.Lat, err = parseFloat(lat); err != nil {
		return PD{}, fmt.Errorf("pd config: PD_PROFILE_LAT: %w", err)
	}
	if c.Profile.Lng, err = parseFloat(lng); err != nil {
		return PD{}, fmt.Errorf("pd config: PD_PROFILE_LNG: %w", err)
	}
	if c.AdvertiseAddr == "" {
		_, port, err := net.SplitHostPort(c.Addr)
		if err != nil {
			return PD{}, fmt.Errorf("pd config: PD_ADDR: %w", err)
		}
		c.AdvertiseAddr = "pd." + c.NodeID + ".saga:" + port
	}
	switch {
	case seeds != "":
		c.Seeds, err = ParseSeeds(seeds)
	case seedsFile != "":
		c.Seeds, err = ReadSeedsFile(seedsFile)
	}
	if err != nil {
		return PD{}, fmt.Errorf("pd config: seeds: %w", err)
	}
	return c, nil
}

func parseFloat(s string) (float64, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.ParseFloat(s, 64)
}

func ParseSeeds(s string) ([]Seed, error) {
	var out []Seed
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		seed, err := parseSeed(entry)
		if err != nil {
			return nil, err
		}
		out = append(out, seed)
	}
	return out, nil
}

func parseSeed(entry string) (Seed, error) {
	if id, addr, ok := strings.Cut(entry, "="); ok {
		id, addr = strings.TrimSpace(id), strings.TrimSpace(addr)
		if !nodeIDPattern.MatchString(id) {
			return Seed{}, fmt.Errorf("%q: node id does not match %s", id, nodeIDPattern)
		}
		if err := checkHostPort(addr); err != nil {
			return Seed{}, err
		}
		return Seed{NodeID: id, Addr: addr}, nil
	}
	if err := checkHostPort(entry); err != nil {
		return Seed{}, err
	}
	host, _, _ := net.SplitHostPort(entry)
	node := strings.TrimSuffix(strings.TrimPrefix(host, "pd."), ".saga")
	if !strings.HasPrefix(host, "pd.") || !strings.HasSuffix(host, ".saga") || !nodeIDPattern.MatchString(node) {
		return Seed{}, fmt.Errorf("%q: use pd.<node>.saga:<port> or <node>=<host:port>", entry)
	}
	return Seed{NodeID: node, Addr: entry}, nil
}

func ReadSeedsFile(path string) ([]Seed, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var entries []string
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, fmt.Errorf("%s: want a JSON list of seeds: %w", path, err)
	}
	return ParseSeeds(strings.Join(entries, ","))
}
