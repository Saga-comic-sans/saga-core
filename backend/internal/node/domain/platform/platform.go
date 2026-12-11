// Package platform is the platform module: the hospitals of the network
// (peers), this node's settings and the audit log.
package platform

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Hospital is a peer of the network; this node has status local.
type Hospital struct {
	ID                                            uuid.UUID
	Node, Name, City, Wilaya, Status              string
	Lat, Lng                                      float64
	IsSelf                                        bool
	LatencyMs, SyncProgress                       *int
	LastSyncAt                                    *time.Time
	BedsFree, BedsTotal, ONegUnits, Ventilators   int
	SharedResources, SharedWorkflows, Departments int
}

// LastSyncMin is the number of minutes since the last sync (0 for this node).
func (h Hospital) LastSyncMin(now time.Time) int {
	if h.LastSyncAt == nil {
		return 0
	}
	return int(now.Sub(*h.LastSyncAt).Minutes())
}

// NodeSettings is this node's single settings row.
type NodeSettings struct {
	HospitalName    string
	Node            string
	SyncIntervalSec int
	ShareByDefault  bool
	OfflineMode     bool // demo flag: simulate an outage
}

// Settings is the node settings merged with the member's preferences.
type Settings struct {
	NodeSettings
	identity.Preferences
}

// AuditRow is a stored audit entry.
type AuditRow struct {
	ID        uuid.UUID
	ActorID   *uuid.UUID
	ActorName string
	Action    string
	Target    string
	Node      string
	At        time.Time
	PrevHash  []byte
	Hash      []byte
}

// Repo is what the platform module needs from storage.
type Repo interface {
	ListPeers(ctx context.Context, tx domain.Tx) ([]Hospital, error)
	Peer(ctx context.Context, tx domain.Tx, id uuid.UUID) (Hospital, error)
	NodeSettings(ctx context.Context, tx domain.Tx) (NodeSettings, error)
	SetNodeSettings(ctx context.Context, tx domain.Tx, s NodeSettings, at time.Time) error
	Preferences(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (identity.Preferences, error)
	SetPreferences(ctx context.Context, tx domain.Tx, p identity.Preferences, at time.Time) error
	ListAudit(ctx context.Context, tx domain.Tx, limit, offset int) ([]AuditRow, int, error)
	AuditChain(ctx context.Context, tx domain.Tx, after uuid.UUID, limit int) ([]AuditRow, error)
}

// Config tunes the module.
type Config struct {
	Demo   bool                            // SAGA_DEMO=1
	Reseed func(ctx context.Context) error // truncates and reseeds the demo data
}

// Service runs the platform use cases.
type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	clock domain.Clock
	cfg   Config
}

// NewService wires the platform module.
func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, cfg Config) *Service {
	return &Service{txr: txr, repo: repo, audit: audit, clock: clock, cfg: cfg}
}

// ListHospitals returns the network. With offline mode every other peer reads offline.
func (s *Service) ListHospitals(ctx context.Context) ([]Hospital, error) {
	list, err := s.repo.ListPeers(ctx, nil)
	if err != nil {
		return nil, err
	}
	ns, err := s.repo.NodeSettings(ctx, nil)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	for i := range list {
		list[i] = offline(list[i], ns.OfflineMode)
	}
	return list, nil
}

// GetHospital returns one peer.
func (s *Service) GetHospital(ctx context.Context, id uuid.UUID) (Hospital, error) {
	h, err := s.repo.Peer(ctx, nil, id)
	if err != nil {
		return Hospital{}, err
	}
	ns, err := s.repo.NodeSettings(ctx, nil)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return Hospital{}, err
	}
	return offline(h, ns.OfflineMode), nil
}

func offline(h Hospital, on bool) Hospital {
	if on && !h.IsSelf {
		h.Status, h.LatencyMs, h.SyncProgress = "offline", nil, nil
	}
	return h
}

// GetSettings returns the node settings and the member's preferences.
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Settings{}, err
	}
	return s.settings(ctx, nil, a.StaffID)
}

func (s *Service) settings(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (Settings, error) {
	ns, err := s.repo.NodeSettings(ctx, tx)
	if err != nil {
		return Settings{}, err
	}
	p, err := s.repo.Preferences(ctx, tx, staffID)
	if errors.Is(err, domain.ErrNotFound) {
		p = identity.DefaultPreferences(staffID)
	} else if err != nil {
		return Settings{}, err
	}
	return Settings{NodeSettings: ns, Preferences: p}, nil
}

// SettingsPatch changes settings; nil fields stay. Node fields are admin only.
type SettingsPatch struct {
	HospitalName, Node            *string
	SyncIntervalSec               *int
	ShareByDefault, OfflineMode   *bool
	NotifyRequests, NotifyRecords *bool
	Digest                        *string
}

func (p SettingsPatch) touchesNode() bool {
	return p.HospitalName != nil || p.Node != nil || p.SyncIntervalSec != nil || p.ShareByDefault != nil || p.OfflineMode != nil
}

var digests = map[string]bool{"off": true, "daily": true, "weekly": true}

// UpdateSettings applies p in one transaction with one audit row.
func (s *Service) UpdateSettings(ctx context.Context, p SettingsPatch) (Settings, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Settings{}, err
	}
	if p.touchesNode() {
		if a, err = domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "update node settings"); err != nil {
			return Settings{}, err
		}
	}
	fields := map[string]string{}
	if p.HospitalName != nil && strings.TrimSpace(*p.HospitalName) == "" {
		fields["hospitalName"] = "Required"
	}
	if p.Node != nil && strings.TrimSpace(*p.Node) == "" {
		fields["node"] = "Required"
	}
	if p.SyncIntervalSec != nil && *p.SyncIntervalSec < 1 {
		fields["syncIntervalSec"] = "Use at least 1 second"
	}
	if p.Digest != nil && !digests[*p.Digest] {
		fields["digest"] = "Use off, daily or weekly"
	}
	if len(fields) > 0 {
		return Settings{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	var out Settings
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		cur, err := s.settings(ctx, tx, a.StaffID)
		if err != nil {
			return err
		}
		set(&cur.HospitalName, p.HospitalName)
		set(&cur.Node, p.Node)
		set(&cur.SyncIntervalSec, p.SyncIntervalSec)
		set(&cur.ShareByDefault, p.ShareByDefault)
		set(&cur.OfflineMode, p.OfflineMode)
		set(&cur.NotifyRequests, p.NotifyRequests)
		set(&cur.NotifyRecords, p.NotifyRecords)
		set(&cur.Digest, p.Digest)
		if p.touchesNode() {
			if err := s.repo.SetNodeSettings(ctx, tx, cur.NodeSettings, now); err != nil {
				return err
			}
		}
		if err := s.repo.SetPreferences(ctx, tx, cur.Preferences, now); err != nil {
			return err
		}
		out = cur
		target := "notification preferences"
		if p.touchesNode() {
			target = "node settings"
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "updated", target))
	})
	return out, err
}

// ListAudit returns one page of the audit log, newest first (admin only).
func (s *Service) ListAudit(ctx context.Context, page, pageSize int) ([]AuditRow, int, error) {
	if _, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "read the audit log"); err != nil {
		return nil, 0, err
	}
	page, pageSize = max(page, 1), min(max(pageSize, 1), 100)
	return s.repo.ListAudit(ctx, nil, pageSize, (page-1)*pageSize)
}

// chainPage is how many audit rows VerifyAudit reads at a time.
const chainPage = 500

// VerifyAudit walks the hash chain in append order and returns the id of the
// first row whose hash or link does not match, or nil when the chain is intact.
func (s *Service) VerifyAudit(ctx context.Context) (*uuid.UUID, error) {
	if _, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "verify the audit log"); err != nil {
		return nil, err
	}
	return VerifyChain(ctx, s.repo)
}

// VerifyChain walks the audit chain of repo; see VerifyAudit.
func VerifyChain(ctx context.Context, repo Repo) (*uuid.UUID, error) {
	var prev []byte
	after := uuid.Nil
	for {
		rows, err := repo.AuditChain(ctx, nil, after, chainPage)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			want := domain.AuditHash(prev, r.ID, r.ActorID, r.Action, r.Target, r.Node)
			if !bytes.Equal(r.PrevHash, prev) || !bytes.Equal(r.Hash, want) {
				id := r.ID
				return &id, nil
			}
			prev, after = r.Hash, r.ID
		}
		if len(rows) < chainPage {
			return nil, nil
		}
	}
}

// Reset truncates and reseeds the demo data; it does not exist outside demo mode.
func (s *Service) Reset(ctx context.Context) error {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return err
	}
	if !s.cfg.Demo || s.cfg.Reseed == nil {
		return domain.ErrNotFound
	}
	return s.cfg.Reseed(ctx)
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}
