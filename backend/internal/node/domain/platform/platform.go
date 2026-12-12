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

func (h Hospital) LastSyncMin(now time.Time) int {
	if h.LastSyncAt == nil {
		return 0
	}
	return int(now.Sub(*h.LastSyncAt).Minutes())
}

type NodeSettings struct {
	HospitalName   string
	Node           string
	ShareByDefault bool
	OfflineMode    bool
}

type Settings struct {
	NodeSettings
	identity.Preferences
}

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

type Config struct {
	Demo         bool
	Reseed       func(ctx context.Context) error
	DevEndpoints bool
	Events       domain.Emitter
}

type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	clock domain.Clock
	cfg   Config
}

func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, cfg Config) *Service {
	return &Service{txr: txr, repo: repo, audit: audit, clock: clock, cfg: cfg}
}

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

// Identity is this node's id and hospital name, public (the sign-in page shows them).
func (s *Service) Identity(ctx context.Context) (node, hospital string, err error) {
	ns, err := s.repo.NodeSettings(ctx, nil)
	if errors.Is(err, domain.ErrNotFound) {
		return "", "", nil
	}
	return ns.Node, ns.HospitalName, err
}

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

type SettingsPatch struct {
	HospitalName, Node            *string
	ShareByDefault, OfflineMode   *bool
	NotifyRequests, NotifyRecords *bool
	Digest                        *string
}

func (p SettingsPatch) touchesNode() bool {
	return p.HospitalName != nil || p.Node != nil || p.ShareByDefault != nil || p.OfflineMode != nil
}

var digests = map[string]bool{"off": true, "daily": true, "weekly": true}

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

func (s *Service) ListAudit(ctx context.Context, page, pageSize int) ([]AuditRow, int, error) {
	if _, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "read the audit log"); err != nil {
		return nil, 0, err
	}
	page, pageSize = max(page, 1), min(max(pageSize, 1), 100)
	return s.repo.ListAudit(ctx, nil, pageSize, (page-1)*pageSize)
}

const chainPage = 500

func (s *Service) VerifyAudit(ctx context.Context) (*uuid.UUID, error) {
	if _, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "verify the audit log"); err != nil {
		return nil, err
	}
	return VerifyChain(ctx, s.repo)
}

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

func (s *Service) Reset(ctx context.Context) error {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return err
	}
	if !s.cfg.Demo || s.cfg.Reseed == nil {
		return domain.ErrNotFound
	}
	return s.cfg.Reseed(ctx)
}

func (s *Service) Ping(ctx context.Context, to string) (domain.EmittedEvent, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return domain.EmittedEvent{}, err
	}
	if !s.cfg.DevEndpoints || s.cfg.Events == nil {
		return domain.EmittedEvent{}, domain.ErrNotFound
	}
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "ping a peer")
	if err != nil {
		return domain.EmittedEvent{}, err
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return domain.EmittedEvent{}, domain.Invalid("to", "required")
	}
	var out domain.EmittedEvent
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		ev, err := s.cfg.Events.Emit(ctx, tx, domain.PeerEvent{
			Type: domain.EventTypePing, Aggregate: "node", To: []string{to}, Data: map[string]string{"message": "ping"},
		})
		if err != nil {
			return err
		}
		out = ev
		return s.audit.Record(ctx, tx, a.Entry(s.clock.Now(), "pinged", to))
	})
	if err != nil {
		return domain.EmittedEvent{}, err
	}
	return out, nil
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}
