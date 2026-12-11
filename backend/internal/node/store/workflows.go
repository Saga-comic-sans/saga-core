package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func toWorkflow(w sqlc.Workflow, runs int32) (workflows.Workflow, error) {
	out := workflows.Workflow{
		ID: w.ID, OriginPeerID: fromPgUUID(w.OriginPeerID), Code: w.Code, Title: w.Title, Description: w.Description,
		Danger: w.Danger, Resource: w.Resource, ResourceType: w.ResourceType, Targets: w.Targets,
		NearestFirst: w.NearestFirst, MaxResponders: int(w.MaxResponders), Roles: w.Roles,
		ResponseMinutes: int(w.ResponseMinutes), Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySMS: w.NotifySms,
		Banner: w.Banner, Status: w.Status, PublishedVersion: int(w.PublishedVersion), DefinedBy: w.DefinedBy,
		PublishedAt: fromPgTime(w.PublishedAt), UpdatedAt: w.UpdatedAt, Version: int(w.Version), Runs: int(runs),
	}
	if out.Roles == nil {
		out.Roles = []string{}
	}
	if err := json.Unmarshal(w.Fields, &out.Fields); err != nil {
		return out, fmt.Errorf("workflow %s fields: %w", w.ID, err)
	}
	if err := json.Unmarshal(w.Nodes, &out.Nodes); err != nil {
		return out, fmt.Errorf("workflow %s nodes: %w", w.ID, err)
	}
	return out, nil
}

func workflowJSON(w workflows.Workflow) (fields, nodes []byte, err error) {
	f, n := w.Fields, w.Nodes
	if f == nil {
		f = []workflows.Field{}
	}
	if n == nil {
		n = []workflows.Node{}
	}
	if fields, err = json.Marshal(f); err != nil {
		return nil, nil, err
	}
	nodes, err = json.Marshal(n)
	return fields, nodes, err
}

func (s *Store) ListWorkflows(ctx context.Context, tx domain.Tx) ([]workflows.Workflow, error) {
	rows, err := s.Q(tx).ListWorkflows(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]workflows.Workflow, len(rows))
	for i, r := range rows {
		if out[i], err = toWorkflow(r.Workflow, r.Runs); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) Workflow(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflows.Workflow, error) {
	r, err := s.Q(tx).GetWorkflow(ctx, id)
	if err != nil {
		return workflows.Workflow{}, mapErr(err)
	}
	return toWorkflow(r.Workflow, r.Runs)
}

func (s *Store) WorkflowForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflows.Workflow, error) {
	if err := s.Q(tx).LockWorkflow(ctx, id); err != nil {
		return workflows.Workflow{}, mapErr(err)
	}
	return s.Workflow(ctx, tx, id)
}

func (s *Store) NextWorkflowNumber(ctx context.Context, tx domain.Tx) (int, error) {
	n, err := s.Q(tx).NextWorkflowNumber(ctx)
	return int(n), mapErr(err)
}

func (s *Store) InsertWorkflow(ctx context.Context, tx domain.Tx, w workflows.Workflow, now time.Time) error {
	fields, nodes, err := workflowJSON(w)
	if err != nil {
		return err
	}
	return mapErr(s.Q(tx).InsertWorkflow(ctx, sqlc.InsertWorkflowParams{
		ID: w.ID, Code: w.Code, Title: w.Title, Description: w.Description, Danger: w.Danger, Resource: w.Resource,
		ResourceType: w.ResourceType, Targets: w.Targets, NearestFirst: w.NearestFirst, MaxResponders: int32(w.MaxResponders),
		Roles: nonNil(w.Roles), Fields: fields, ResponseMinutes: int32(w.ResponseMinutes), Escalate: w.Escalate,
		EscalateTo: w.EscalateTo, NotifySms: w.NotifySMS, Banner: w.Banner, Nodes: nodes, Status: w.Status,
		PublishedVersion: int32(w.PublishedVersion), DefinedBy: w.DefinedBy, PublishedAt: pgTime(w.PublishedAt), CreatedAt: now,
	}))
}

func (s *Store) SaveWorkflow(ctx context.Context, tx domain.Tx, w workflows.Workflow, now time.Time) (int, error) {
	fields, nodes, err := workflowJSON(w)
	if err != nil {
		return 0, err
	}
	n, err := s.Q(tx).UpdateWorkflow(ctx, sqlc.UpdateWorkflowParams{
		ID: w.ID, Version: int64(w.Version), Title: w.Title, Description: w.Description, Danger: w.Danger,
		Resource: w.Resource, ResourceType: w.ResourceType, Targets: w.Targets, NearestFirst: w.NearestFirst,
		MaxResponders: int32(w.MaxResponders), Roles: nonNil(w.Roles), Fields: fields, ResponseMinutes: int32(w.ResponseMinutes),
		Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySMS, Banner: w.Banner, Nodes: nodes,
		Status: w.Status, PublishedVersion: int32(w.PublishedVersion), PublishedAt: pgTime(w.PublishedAt), UpdatedAt: now,
	})
	if err != nil {
		return 0, mapErr(err)
	}
	if n == 0 {
		return 0, fmt.Errorf("workflow %s changed meanwhile: %w", w.ID, domain.ErrConflict)
	}
	return w.Version + 1, nil
}

func (s *Store) UpsertReceivedWorkflow(ctx context.Context, tx domain.Tx, w workflows.Workflow, now time.Time) (bool, error) {
	fields, nodes, err := workflowJSON(w)
	if err != nil {
		return false, err
	}
	n, err := s.Q(tx).UpsertReceivedWorkflow(ctx, sqlc.UpsertReceivedWorkflowParams{
		ID: w.ID, OriginPeerID: pgUUID(w.OriginPeerID), Code: w.Code, Title: w.Title, Description: w.Description,
		Danger: w.Danger, Resource: w.Resource, ResourceType: w.ResourceType, Targets: w.Targets,
		NearestFirst: w.NearestFirst, MaxResponders: int32(w.MaxResponders), Roles: nonNil(w.Roles), Fields: fields,
		ResponseMinutes: int32(w.ResponseMinutes), Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySMS,
		Banner: w.Banner, Nodes: nodes, Status: w.Status, PublishedVersion: int32(w.PublishedVersion),
		DefinedBy: w.DefinedBy, PublishedAt: pgTime(w.PublishedAt), At: now,
	})
	return n > 0, mapErr(err)
}

func (s *Store) ArchiveReceivedWorkflow(ctx context.Context, tx domain.Tx, origin uuid.UUID, code string, publishedVersion int, now time.Time) (bool, error) {
	n, err := s.Q(tx).ArchiveReceivedWorkflow(ctx, sqlc.ArchiveReceivedWorkflowParams{
		At: now, OriginPeerID: pgUUID(&origin), Code: code, PublishedVersion: int32(publishedVersion),
	})
	return n > 0, mapErr(err)
}

func (s *Store) ReceivedWorkflowID(ctx context.Context, tx domain.Tx, origin uuid.UUID, code string) (uuid.UUID, error) {
	id, err := s.Q(tx).ReceivedWorkflowID(ctx, sqlc.ReceivedWorkflowIDParams{OriginPeerID: pgUUID(&origin), Code: code})
	return id, mapErr(err)
}

// nonNil keeps a NOT NULL text[] column from receiving NULL.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
