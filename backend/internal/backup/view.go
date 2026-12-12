package backup

import (
	"crypto/x509"
	"strconv"
	"sync"
	"time"

	"github.com/hikiuzrx/saga/internal/node/cluster"
)

type Settings struct {
	DefaultRF  int
	RF         map[string]int
	W          int
	KeepBase   int
	DownGrace  time.Duration
	Diverse    bool
	QuotaBytes int64
}

func DefaultSettings() Settings {
	return Settings{DefaultRF: 2, RF: map[string]int{}, W: 1, KeepBase: 3, DownGrace: 24 * time.Hour, Diverse: true}
}

func (s Settings) RFFor(owner string) int {
	if rf, ok := s.RF[owner]; ok && rf > 0 {
		return rf
	}
	return s.DefaultRF
}

func (s Settings) Apply(cfg map[string]string) Settings {
	out := s
	out.RF = map[string]int{}
	for k, v := range s.RF {
		out.RF[k] = v
	}
	for k, v := range cfg {
		switch {
		case k == "backup.default_rf":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				out.DefaultRF = n
			}
		case len(k) > len("backup.rf.") && k[:len("backup.rf.")] == "backup.rf.":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				out.RF[k[len("backup.rf."):]] = n
			}
		case k == "backup.write_quorum":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				out.W = n
			}
		case k == "backup.keep_base":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				out.KeepBase = n
			}
		case k == "backup.down_grace":
			if d, err := time.ParseDuration(v); err == nil && d >= 0 {
				out.DownGrace = d
			}
		case k == "backup.diverse":
			if b, err := strconv.ParseBool(v); err == nil {
				out.Diverse = b
			}
		}
	}
	return out
}

type Members struct {
	Snapshot func() (cluster.Snapshot, bool)
	Revoke   func(chain []*x509.Certificate) error
	Now      func() time.Time

	mu       sync.RWMutex
	settings Settings
}

func NewMembers(snapshot func() (cluster.Snapshot, bool), revoke func([]*x509.Certificate) error, s Settings) *Members {
	return &Members{Snapshot: snapshot, Revoke: revoke, Now: time.Now, settings: s}
}

func (m *Members) Settings() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

func (m *Members) SetSettings(s Settings) {
	m.mu.Lock()
	m.settings = s
	m.mu.Unlock()
}

func (m *Members) usable(mb cluster.Member, grace time.Duration) bool {
	if !mb.Active() {
		return false
	}
	if !mb.Down {
		return true
	}
	return m.Now().Sub(time.UnixMilli(mb.LeaseExpiresUnixMs)) < grace
}

func (m *Members) Candidates() []Candidate {
	s, ok := m.Snapshot()
	if !ok {
		return nil
	}
	grace := m.Settings().DownGrace
	var out []Candidate
	for _, mb := range s.Members {
		if m.usable(mb, grace) {
			out = append(out, Candidate{NodeID: mb.NodeID, City: mb.Profile.City})
		}
	}
	return out
}

func (m *Members) Placement(owner string) Placement {
	st := m.Settings()
	return Place(owner, m.Candidates(), st.RFFor(owner), st.Diverse)
}

func (m *Members) Online(owner string) bool {
	s, ok := m.Snapshot()
	if !ok {
		return true
	}
	mb, found := s.Member(owner)
	return found && m.usable(mb, m.Settings().DownGrace)
}

func (m *Members) Addr(node string) string {
	s, ok := m.Snapshot()
	if !ok {
		return ""
	}
	mb, found := s.Member(node)
	if !found {
		return ""
	}
	return mb.BackupAddr
}

func (m *Members) CheckRevocation(chain []*x509.Certificate) error {
	if m.Revoke == nil {
		return nil
	}
	return m.Revoke(chain)
}
