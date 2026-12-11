package store

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func toHospital(p sqlc.Peer) platform.Hospital {
	h := platform.Hospital{
		ID: p.ID, Node: p.NodeID, Name: p.Name, City: p.City, Wilaya: p.Wilaya, Status: p.Status, IsSelf: p.IsSelf,
		LastSyncAt: fromPgTime(p.LastSyncAt), BedsFree: int(p.BedsFree), BedsTotal: int(p.BedsTotal), ONegUnits: int(p.ONegUnits),
		Ventilators: int(p.Ventilators), SharedResources: int(p.SharedResources), SharedWorkflows: int(p.SharedWorkflows), Departments: int(p.Departments),
	}
	if p.Lat != nil {
		h.Lat = *p.Lat
	}
	if p.Lng != nil {
		h.Lng = *p.Lng
	}
	if p.LatencyMs != nil {
		v := int(*p.LatencyMs)
		h.LatencyMs = &v
	}
	if p.SyncProgress != nil {
		v := int(*p.SyncProgress)
		h.SyncProgress = &v
	}
	return h
}

// ListPeers implements platform.Repo.
func (s *Store) ListPeers(ctx context.Context, tx domain.Tx) ([]platform.Hospital, error) {
	rows, err := s.Q(tx).ListPeers(ctx)
	out := make([]platform.Hospital, len(rows))
	for i, p := range rows {
		out[i] = toHospital(p)
	}
	return out, mapErr(err)
}

// Peer implements platform.Repo.
func (s *Store) Peer(ctx context.Context, tx domain.Tx, id uuid.UUID) (platform.Hospital, error) {
	p, err := s.Q(tx).GetPeer(ctx, id)
	return toHospital(p), mapErr(err)
}

// NodeSettings implements platform.Repo.
func (s *Store) NodeSettings(ctx context.Context, tx domain.Tx) (platform.NodeSettings, error) {
	n, err := s.Q(tx).GetNodeSettings(ctx)
	return platform.NodeSettings{
		HospitalName: n.HospitalName, Node: n.NodeID, SyncIntervalSec: int(n.SyncIntervalSec),
		ShareByDefault: n.ShareByDefault, OfflineMode: n.OfflineMode,
	}, mapErr(err)
}

// SetNodeSettings implements platform.Repo.
func (s *Store) SetNodeSettings(ctx context.Context, tx domain.Tx, n platform.NodeSettings, now time.Time) error {
	return mapErr(s.Q(tx).UpsertNodeSettings(ctx, sqlc.UpsertNodeSettingsParams{
		HospitalName: n.HospitalName, NodeID: n.Node, SyncIntervalSec: int32(n.SyncIntervalSec),
		ShareByDefault: n.ShareByDefault, OfflineMode: n.OfflineMode, UpdatedAt: now,
	}))
}

func toAuditRow(e sqlc.AuditEvent) platform.AuditRow {
	return platform.AuditRow{
		ID: e.ID, ActorID: fromPgUUID(e.ActorID), ActorName: e.ActorName, Action: e.Action, Target: e.Target,
		Node: e.NodeID, At: e.At, PrevHash: e.PrevHash, Hash: e.Hash,
	}
}

// ListAudit implements platform.Repo.
func (s *Store) ListAudit(ctx context.Context, tx domain.Tx, limit, offset int) ([]platform.AuditRow, int, error) {
	q := s.Q(tx)
	rows, err := q.ListAuditEvents(ctx, sqlc.ListAuditEventsParams{Limit: int32(limit), Offset: int32(offset)})
	if err != nil {
		return nil, 0, mapErr(err)
	}
	total, err := q.CountAuditEvents(ctx)
	out := make([]platform.AuditRow, len(rows))
	for i, e := range rows {
		out[i] = toAuditRow(e)
	}
	return out, int(total), mapErr(err)
}

// AuditChain implements platform.Repo.
func (s *Store) AuditChain(ctx context.Context, tx domain.Tx, after uuid.UUID, limit int) ([]platform.AuditRow, error) {
	rows, err := s.Q(tx).AuditChainPage(ctx, sqlc.AuditChainPageParams{After: after, PageSize: int32(limit)})
	out := make([]platform.AuditRow, len(rows))
	for i, e := range rows {
		out[i] = toAuditRow(e)
	}
	return out, mapErr(err)
}
