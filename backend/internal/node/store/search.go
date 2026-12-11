package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/search"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// SearchRepo implements search.Repo.
func (s *Store) SearchRepo() search.Repo { return searchRepo{s} }

type searchRepo struct{ *Store }

func (r searchRepo) Patients(ctx context.Context, tx domain.Tx, pattern, dept string, limit int) ([]search.Patient, error) {
	rows, err := r.Q(tx).SearchPatients(ctx, sqlc.SearchPatientsParams{Pattern: pattern, Dept: dept, MaxRows: int32(limit)})
	out := make([]search.Patient, len(rows))
	for i, p := range rows {
		out[i] = search.Patient{ID: p.ID, First: p.FirstName, Last: p.LastName, MRN: p.Mrn, NIN: deref(p.Nin), Ward: p.Ward, Bed: deref(p.Bed), Dept: p.DepartmentID}
	}
	return out, mapErr(err)
}

func (r searchRepo) LiveVersions(ctx context.Context, tx domain.Tx, ids []uuid.UUID) ([]search.Version, error) {
	rows, err := r.Q(tx).LiveVersions(ctx, ids)
	out := make([]search.Version, len(rows))
	for i, v := range rows {
		out[i] = search.Version{PatientID: v.PatientID, Number: int(v.Number), Author: v.AuthorName}
	}
	return out, mapErr(err)
}

func (r searchRepo) Peers(ctx context.Context, tx domain.Tx) ([]search.Peer, error) {
	rows, err := r.Q(tx).ListPeers(ctx)
	out := make([]search.Peer, len(rows))
	for i, p := range rows {
		out[i] = toSearchPeer(p)
	}
	return out, mapErr(err)
}

func toSearchPeer(p sqlc.Peer) search.Peer {
	return search.Peer{ID: p.ID, Node: p.NodeID, Name: p.Name, City: p.City, Status: p.Status, IsSelf: p.IsSelf}
}

func (r searchRepo) Peer(ctx context.Context, tx domain.Tx, id uuid.UUID) (search.Peer, error) {
	p, err := r.Q(tx).GetPeer(ctx, id)
	return toSearchPeer(p), mapErr(err)
}

func (r searchRepo) OfflineMode(ctx context.Context, tx domain.Tx) (bool, error) {
	n, err := r.Q(tx).GetNodeSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return n.OfflineMode, err
}

func (r searchRepo) Replicas(ctx context.Context, tx domain.Tx, nin string) ([]search.Replica, error) {
	rows, err := r.Q(tx).SearchReplicas(ctx, nin)
	out := make([]search.Replica, len(rows))
	for i, p := range rows {
		out[i] = search.Replica{ID: p.ID, PeerID: p.OriginPeerID.Bytes, AdmittedAt: p.AdmittedAt}
	}
	return out, mapErr(err)
}

func (r searchRepo) Resources(ctx context.Context, tx domain.Tx, dept, pattern string, limit int) ([]search.Resource, error) {
	rows, err := r.Q(tx).SearchResources(ctx, sqlc.SearchResourcesParams{Dept: dept, Pattern: pattern, MaxRows: int32(limit)})
	out := make([]search.Resource, len(rows))
	for i, x := range rows {
		out[i] = search.Resource{ID: x.ID, Code: x.Code, Name: x.Name, Status: x.Status}
	}
	return out, mapErr(err)
}

func (r searchRepo) Workflows(ctx context.Context, tx domain.Tx, pattern string, limit int) ([]search.Workflow, error) {
	rows, err := r.Q(tx).SearchWorkflows(ctx, sqlc.SearchWorkflowsParams{Pattern: pattern, MaxRows: int32(limit)})
	out := make([]search.Workflow, len(rows))
	for i, x := range rows {
		out[i] = search.Workflow{ID: x.ID, Code: x.Code, Title: x.Title, Danger: x.Danger}
	}
	return out, mapErr(err)
}

func (r searchRepo) InsertAccessRequest(ctx context.Context, tx domain.Tx, a search.AccessRequest) error {
	by := a.RequestedBy
	return mapErr(r.Q(tx).InsertAccessRequest(ctx, sqlc.InsertAccessRequestParams{
		ID: a.ID, PatientRef: a.PatientRef, HolderPeerID: a.HolderID, RequestedBy: pgUUID(&by), Reason: a.Reason, Status: a.Status, CreatedAt: a.CreatedAt,
	}))
}

func (r searchRepo) InsertOutbox(ctx context.Context, tx domain.Tx, e search.OutboxEvent) error {
	return mapErr(r.Q(tx).InsertOutbox(ctx, sqlc.InsertOutboxParams{
		EventID: e.ID, Aggregate: e.Aggregate, AggregateID: e.AggregateID, Version: int32(e.Version), Hlc: e.HLC, Type: e.Type,
		SchemaVersion: int32(e.SchemaVersion), Data: e.Data, ToPeerIds: e.ToPeers, CreatedAt: e.At,
	}))
}
