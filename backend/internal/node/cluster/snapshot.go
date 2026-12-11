package cluster

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/pkg/json"
)

const (
	StatusApproved = "approved"
	StatusRevoked  = "revoked"
	StatusRemoved  = "removed"
)

type Profile struct {
	Name string  `json:"name"`
	City string  `json:"city"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

type Member struct {
	NodeID             string  `json:"node_id"`
	PDAddr             string  `json:"pd_addr"`
	GRPCAddr           string  `json:"grpc_addr"`
	NATSURL            string  `json:"nats_url"`
	BackupAddr         string  `json:"backup_addr,omitempty"`
	Profile            Profile `json:"profile"`
	Status             string  `json:"status"`
	Voter              bool    `json:"voter"`
	CAFingerprint      string  `json:"ca_fingerprint"`
	LeaseExpiresUnixMs int64   `json:"lease_expires_unix_ms"`
	Down               bool    `json:"down"`
}

func (m Member) Active() bool { return m.Status == StatusApproved }

type Transfer struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Index uint64 `json:"index"`
}

type Snapshot struct {
	Members      []Member          `json:"members"`
	Revoked      map[string]string `json:"revoked"`
	Transfers    []Transfer        `json:"transfers"`
	AppliedIndex uint64            `json:"applied_index"`
	ReceivedAt   time.Time         `json:"received_at"`
}

func (s Snapshot) Member(node string) (Member, bool) {
	for _, m := range s.Members {
		if m.NodeID == node {
			return m, true
		}
	}
	return Member{}, false
}

func FromProto(r *pdv1.WatchResponse, at time.Time) Snapshot {
	s := Snapshot{AppliedIndex: r.GetAppliedIndex(), ReceivedAt: at, Revoked: map[string]string{}}
	for _, m := range r.GetMembers() {
		p := m.GetProfile()
		s.Members = append(s.Members, Member{
			NodeID: m.GetNodeId(), PDAddr: m.GetAddr(), GRPCAddr: m.GetGrpcAddr(), NATSURL: m.GetNatsUrl(),
			BackupAddr: m.GetBackupAddr(), Status: m.GetStatus(), Voter: m.GetVoter(), CAFingerprint: m.GetCaFingerprint(),
			LeaseExpiresUnixMs: m.GetLeaseExpiresUnixMs(), Down: m.GetDown(),
			Profile: Profile{Name: p.GetName(), City: p.GetCity(), Lat: p.GetLat(), Lng: p.GetLng()},
		})
	}
	for _, rv := range r.GetRevoked() {
		s.Revoked[rv.GetCaFingerprint()] = rv.GetNodeId()
	}
	for _, t := range r.GetTransfers() {
		s.Transfers = append(s.Transfers, Transfer{From: t.GetFrom(), To: t.GetTo(), Index: t.GetIndex()})
	}
	return s
}

func LoadCache(path string) (Snapshot, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return Snapshot{}, false, fmt.Errorf("cluster cache %s: %w", path, err)
	}
	if s.Revoked == nil {
		s.Revoked = map[string]string{}
	}
	return s, true, nil
}

func SaveCache(path string, s Snapshot) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".members-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return hex.EncodeToString(sum[:])
}
