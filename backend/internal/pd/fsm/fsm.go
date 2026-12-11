package fsm

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/hikiuzrx/saga/pkg/json"
)

const (
	TypeSetConfig     = "set_config"
	TypeRenewLease    = "renew_lease"
	TypeUpdateProfile = "update_profile"
	TypeRevoke        = "revoke"
	TypeDecommission  = "decommission"
	TypeBackupReport  = "backup_report"
	TypeUpdateAddrs   = "update_addresses"
	TypeRevokeCA      = "revoke_intermediate"
)

const (
	StatusApproved = "approved"
	StatusRevoked  = "revoked"
	StatusRemoved  = "removed"
)

var Versions = map[string]int{
	TypeSetConfig: 1, TypeRenewLease: 1, TypeUpdateProfile: 1, TypeRevoke: 1, TypeDecommission: 1, TypeBackupReport: 1, TypeUpdateAddrs: 1, TypeRevokeCA: 1,
}

var (
	ErrUnknownCommand = errors.New("fsm: unknown command type or version")
	ErrInvalidCommand = errors.New("fsm: invalid command")
	ErrUnknownMember  = errors.New("fsm: unknown member")
)

type Command struct {
	Type      string          `json:"type"`
	Version   int             `json:"version"`
	RequestID uint64          `json:"request_id"`
	Payload   json.RawMessage `json:"payload"`
}

type SetConfig struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type RenewLease struct {
	NodeID        string `json:"node_id"`
	RenewedUnixMs int64  `json:"renewed_unix_ms"`
	TTLMs         int64  `json:"ttl_ms"`
}

type UpdateProfile struct {
	NodeID  string  `json:"node_id"`
	Profile Profile `json:"profile"`
}

type Revoke struct {
	NodeID string `json:"node_id"`
}

type Decommission struct {
	NodeID   string `json:"node_id"`
	NewOwner string `json:"new_owner"`
}

type UpdateAddresses struct {
	NodeID     string `json:"node_id"`
	Addr       string `json:"addr"`
	GRPCAddr   string `json:"grpc_addr"`
	NATSURL    string `json:"nats_url"`
	BackupAddr string `json:"backup_addr"`
}

type BackupReport struct {
	Owner          string            `json:"owner"`
	Replicas       []string          `json:"replicas"`
	LatestBase     string            `json:"latest_base"`
	LatestBaseUnix int64             `json:"latest_base_unix_ms"`
	SafeWAL        map[string]string `json:"safe_wal"`
	ReportedIndex  uint64            `json:"reported_index"`
}

type Profile struct {
	Name string  `json:"name"`
	City string  `json:"city"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

type Member struct {
	RaftID             uint64  `json:"raft_id"`
	NodeID             string  `json:"node_id"`
	Addr               string  `json:"addr"`
	GRPCAddr           string  `json:"grpc_addr,omitempty"`
	NATSURL            string  `json:"nats_url,omitempty"`
	BackupAddr         string  `json:"backup_addr,omitempty"`
	Profile            Profile `json:"profile"`
	Status             string  `json:"status"`
	Voter              bool    `json:"voter"`
	CAFingerprint      string  `json:"ca_fingerprint,omitempty"`
	LeaseExpiresUnixMs int64   `json:"lease_expires_unix_ms"`
}

type Transfer struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Index uint64 `json:"index"`
}

type Result struct {
	Index uint64 `json:"index"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
}

func Validate(c Command) error {
	v, ok := Versions[c.Type]
	if !ok || v != c.Version {
		return fmt.Errorf("%w: %s v%d", ErrUnknownCommand, c.Type, c.Version)
	}
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalidCommand, what) }
	switch c.Type {
	case TypeSetConfig:
		var p SetConfig
		if json.Unmarshal(c.Payload, &p) != nil || p.Key == "" {
			return bad("set_config needs a key")
		}
	case TypeRenewLease:
		var p RenewLease
		if json.Unmarshal(c.Payload, &p) != nil || p.NodeID == "" || p.TTLMs <= 0 {
			return bad("renew_lease needs a node and a ttl")
		}
	case TypeUpdateProfile:
		var p UpdateProfile
		if json.Unmarshal(c.Payload, &p) != nil || p.NodeID == "" {
			return bad("update_profile needs a node")
		}
	case TypeRevoke, TypeRevokeCA:
		var p Revoke
		if json.Unmarshal(c.Payload, &p) != nil || p.NodeID == "" {
			return bad("revoke needs a node")
		}
	case TypeDecommission:
		var p Decommission
		if json.Unmarshal(c.Payload, &p) != nil || p.NodeID == "" || p.NewOwner == "" || p.NewOwner == p.NodeID {
			return bad("decommission needs a node and a different new owner")
		}
	case TypeBackupReport:
		var p BackupReport
		if json.Unmarshal(c.Payload, &p) != nil || p.Owner == "" {
			return bad("backup_report needs an owner")
		}
	case TypeUpdateAddrs:
		var p UpdateAddresses
		if json.Unmarshal(c.Payload, &p) != nil || p.NodeID == "" || p.Addr == "" {
			return bad("update_addresses needs a node and its pd address")
		}
	}
	return nil
}

func NewCommand(typ string, payload any) (Command, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return Command{}, err
	}
	return Command{Type: typ, Version: Versions[typ], Payload: b}, nil
}

func NewSetConfig(key, value string) (Command, error) {
	return NewCommand(TypeSetConfig, SetConfig{Key: key, Value: value})
}

type state struct {
	Applied   uint64                  `json:"applied"`
	Members   map[string]Member       `json:"members"`
	Config    map[string]string       `json:"config"`
	Revoked   map[string]string       `json:"revoked"`
	Transfers []Transfer              `json:"transfers"`
	Backups   map[string]BackupReport `json:"backups"`
}

func newState() state {
	return state{Members: map[string]Member{}, Config: map[string]string{}, Revoked: map[string]string{}, Backups: map[string]BackupReport{}}
}

type FSM struct {
	mu      sync.RWMutex
	s       state
	changed chan struct{}
}

func New() *FSM { return &FSM{s: newState(), changed: make(chan struct{})} }

func (f *FSM) Changed() <-chan struct{} {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.changed
}

func (f *FSM) notify() {
	close(f.changed)
	f.changed = make(chan struct{})
}

func (f *FSM) Apply(index uint64, data []byte) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if index <= f.s.Applied {
		return Result{Index: index}, nil
	}
	f.s.Applied = index
	defer f.notify()
	var c Command
	if err := json.Unmarshal(data, &c); err != nil {
		return Result{Index: index}, fmt.Errorf("%w: %v", ErrInvalidCommand, err)
	}
	if err := Validate(c); err != nil {
		return Result{Index: index}, err
	}
	res := Result{Index: index}
	switch c.Type {
	case TypeSetConfig:
		var p SetConfig
		_ = json.Unmarshal(c.Payload, &p)
		f.s.Config[p.Key] = p.Value
		res.Key, res.Value = p.Key, p.Value
	case TypeRenewLease:
		var p RenewLease
		_ = json.Unmarshal(c.Payload, &p)
		m, ok := f.s.Members[p.NodeID]
		if !ok || m.Status != StatusApproved {
			return res, fmt.Errorf("%w %q", ErrUnknownMember, p.NodeID)
		}
		if exp := p.RenewedUnixMs + p.TTLMs; exp > m.LeaseExpiresUnixMs {
			m.LeaseExpiresUnixMs = exp
		}
		f.s.Members[p.NodeID] = m
	case TypeUpdateProfile:
		var p UpdateProfile
		_ = json.Unmarshal(c.Payload, &p)
		m, ok := f.s.Members[p.NodeID]
		if !ok || m.Status != StatusApproved {
			return res, fmt.Errorf("%w %q", ErrUnknownMember, p.NodeID)
		}
		m.Profile = p.Profile
		f.s.Members[p.NodeID] = m
	case TypeRevoke:
		var p Revoke
		_ = json.Unmarshal(c.Payload, &p)
		if err := f.revoke(p.NodeID, StatusRevoked); err != nil {
			return res, err
		}
	case TypeRevokeCA:
		var p Revoke
		_ = json.Unmarshal(c.Payload, &p)
		m, ok := f.s.Members[p.NodeID]
		if !ok {
			return res, fmt.Errorf("%w %q", ErrUnknownMember, p.NodeID)
		}
		if m.CAFingerprint != "" {
			f.s.Revoked[m.CAFingerprint] = p.NodeID
		}
	case TypeDecommission:
		var p Decommission
		_ = json.Unmarshal(c.Payload, &p)
		if err := f.revoke(p.NodeID, StatusRemoved); err != nil {
			return res, err
		}
		f.s.Transfers = append(f.s.Transfers, Transfer{From: p.NodeID, To: p.NewOwner, Index: index})
	case TypeBackupReport:
		var p BackupReport
		_ = json.Unmarshal(c.Payload, &p)
		if _, ok := f.s.Members[p.Owner]; !ok {
			return res, fmt.Errorf("%w %q", ErrUnknownMember, p.Owner)
		}
		p.ReportedIndex = index
		f.s.Backups[p.Owner] = p
	case TypeUpdateAddrs:
		var p UpdateAddresses
		_ = json.Unmarshal(c.Payload, &p)
		m, ok := f.s.Members[p.NodeID]
		if !ok || m.Status != StatusApproved {
			return res, fmt.Errorf("%w %q", ErrUnknownMember, p.NodeID)
		}
		m.Addr, m.GRPCAddr, m.NATSURL, m.BackupAddr = p.Addr, p.GRPCAddr, p.NATSURL, p.BackupAddr
		f.s.Members[p.NodeID] = m
	}
	return res, nil
}

func (f *FSM) revoke(node, status string) error {
	m, ok := f.s.Members[node]
	if !ok {
		return fmt.Errorf("%w %q", ErrUnknownMember, node)
	}
	if m.CAFingerprint != "" {
		f.s.Revoked[m.CAFingerprint] = node
	}
	m.Status = status
	f.s.Members[node] = m
	return nil
}

func (f *FSM) MarkApplied(index uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if index > f.s.Applied {
		f.s.Applied = index
	}
}

func (f *FSM) AddMember(index uint64, m Member, voter bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	defer f.notify()
	if index > f.s.Applied {
		f.s.Applied = index
	}
	if old, ok := f.s.Members[m.NodeID]; ok && m.Addr == "" {
		old.Voter = voter
		f.s.Members[m.NodeID] = old
		return
	}
	if old, ok := f.s.Members[m.NodeID]; ok && old.LeaseExpiresUnixMs > m.LeaseExpiresUnixMs {
		m.LeaseExpiresUnixMs = old.LeaseExpiresUnixMs
	}
	if m.Status == "" {
		m.Status = StatusApproved
	}
	m.Voter = voter
	f.s.Members[m.NodeID] = m
}

func (f *FSM) SetVoter(index uint64, raftID uint64, voter bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	defer f.notify()
	if index > f.s.Applied {
		f.s.Applied = index
	}
	for k, m := range f.s.Members {
		if m.RaftID == raftID {
			m.Voter = voter
			f.s.Members[k] = m
		}
	}
}

func (f *FSM) RemoveMember(index uint64, raftID uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	defer f.notify()
	if index > f.s.Applied {
		f.s.Applied = index
	}
	for k, m := range f.s.Members {
		if m.RaftID == raftID {
			m.Voter = false
			if m.Status == StatusApproved {
				m.Status = StatusRemoved
			}
			f.s.Members[k] = m
		}
	}
}

func (f *FSM) Applied() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.s.Applied
}

func (f *FSM) Config(key string) (string, bool, uint64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	v, ok := f.s.Config[key]
	return v, ok, f.s.Applied
}

func (f *FSM) Members() ([]Member, uint64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]Member, 0, len(f.s.Members))
	for _, m := range f.s.Members {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out, f.s.Applied
}

func (f *FSM) Member(node string) (Member, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	m, ok := f.s.Members[node]
	return m, ok
}

func (f *FSM) Revoked(fingerprint string) (string, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	n, ok := f.s.Revoked[fingerprint]
	return n, ok
}

func (f *FSM) RevokedList() map[string]string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[string]string, len(f.s.Revoked))
	for k, v := range f.s.Revoked {
		out[k] = v
	}
	return out
}

func (f *FSM) Backups() map[string]BackupReport {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[string]BackupReport, len(f.s.Backups))
	for k, v := range f.s.Backups {
		out[k] = v
	}
	return out
}

func (f *FSM) Transfers() []Transfer {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return append([]Transfer(nil), f.s.Transfers...)
}

func (f *FSM) Snapshot() ([]byte, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return json.Marshal(f.s)
}

func (f *FSM) Restore(data []byte) error {
	s := newState()
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s); err != nil {
			return fmt.Errorf("fsm restore: %w", err)
		}
		if s.Members == nil {
			s.Members = map[string]Member{}
		}
		if s.Config == nil {
			s.Config = map[string]string{}
		}
		if s.Revoked == nil {
			s.Revoked = map[string]string{}
		}
		if s.Backups == nil {
			s.Backups = map[string]BackupReport{}
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.s = s
	f.notify()
	return nil
}

func (f *FSM) SetSoleVoter(node string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, m := range f.s.Members {
		m.Voter = k == node
		f.s.Members[k] = m
	}
}
