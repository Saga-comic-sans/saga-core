package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/workflow"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func toWorkflow(r sqlc.GetWorkflowRow) (workflow.Workflow, error) {
	w := workflow.Workflow{
		ID: r.ID, OriginPeerID: fromPgUUID(r.OriginPeerID), HospitalID: r.HospitalID, Code: r.Code, Title: r.Title,
		Description: r.Description, Danger: r.Danger, Resource: r.Resource, ResourceType: r.ResourceType, Targets: r.Targets,
		NearestFirst: r.NearestFirst, MaxResponders: int(r.MaxResponders), Roles: r.Roles,
		ResponseMinutes: int(r.ResponseMinutes), Escalate: r.Escalate, EscalateTo: r.EscalateTo, NotifySms: r.NotifySms,
		Banner: r.Banner, Status: r.Status, PublishedVersion: int(r.PublishedVersion), DefinedBy: r.DefinedBy,
		PublishedAt: fromPgTime(r.PublishedAt), UpdatedAt: r.UpdatedAt, Runs: int(r.Runs), Version: r.Version,
		Scope: r.Scope,
	}
	if len(w.Targets) == 0 {
		w.Targets = nil
	}
	if err := json.Unmarshal(r.Fields, &w.Fields); err != nil {
		return w, fmt.Errorf("workflow %s fields: %w", r.ID, err)
	}
	if err := json.Unmarshal(r.Nodes, &w.Nodes); err != nil {
		return w, fmt.Errorf("workflow %s nodes: %w", r.ID, err)
	}
	if err := json.Unmarshal(r.Actions, &w.Actions); err != nil {
		return w, fmt.Errorf("workflow %s actions: %w", r.ID, err)
	}
	return w, nil
}

func workflowJSON(w workflow.Workflow) (fields, nodes, actions []byte, err error) {
	if fields, err = json.Marshal(w.Fields); err != nil {
		return nil, nil, nil, err
	}
	if nodes, err = json.Marshal(w.Nodes); err != nil {
		return nil, nil, nil, err
	}
	if w.Actions == nil {
		w.Actions = []workflow.Action{}
	}
	actions, err = json.Marshal(w.Actions)
	return fields, nodes, actions, err
}

func scopeOf(w workflow.Workflow) string {
	if w.Scope == "" {
		return workflow.ScopeExternal
	}
	return w.Scope
}

func (s *Store) ListWorkflows(ctx context.Context, tx domain.Tx) ([]workflow.Workflow, error) {
	rows, err := s.Q(tx).ListWorkflows(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]workflow.Workflow, len(rows))
	for i, r := range rows {
		if out[i], err = toWorkflow(sqlc.GetWorkflowRow(r)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) Workflow(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflow.Workflow, error) {
	r, err := s.Q(tx).GetWorkflow(ctx, id)
	if err != nil {
		return workflow.Workflow{}, mapErr(err)
	}
	return toWorkflow(r)
}

func (s *Store) WorkflowForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflow.Workflow, error) {
	if err := s.Q(tx).LockWorkflow(ctx, id); err != nil {
		return workflow.Workflow{}, mapErr(err)
	}
	return s.Workflow(ctx, tx, id)
}

func (s *Store) NextWorkflowNumber(ctx context.Context, tx domain.Tx) (int, error) {
	n, err := s.Q(tx).NextWorkflowNumber(ctx)
	return int(n), mapErr(err)
}

func (s *Store) InsertWorkflow(ctx context.Context, tx domain.Tx, w workflow.Workflow) error {
	fields, nodes, actions, err := workflowJSON(w)
	if err != nil {
		return err
	}
	return mapErr(s.Q(tx).InsertWorkflow(ctx, sqlc.InsertWorkflowParams{
		ID: w.ID, OriginPeerID: pgUUID(w.OriginPeerID), Code: w.Code, Title: w.Title, Description: w.Description,
		Danger: w.Danger, Resource: w.Resource, ResourceType: w.ResourceType, Targets: w.Targets,
		NearestFirst: w.NearestFirst, MaxResponders: int32(w.MaxResponders), Roles: w.Roles, Fields: fields,
		ResponseMinutes: int32(w.ResponseMinutes), Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySms,
		Banner: w.Banner, Nodes: nodes, Status: w.Status, PublishedVersion: int32(w.PublishedVersion),
		DefinedBy: w.DefinedBy, PublishedAt: pgTime(w.PublishedAt), UpdatedAt: w.UpdatedAt,
		Scope: scopeOf(w), Actions: actions,
	}))
}

func (s *Store) SaveWorkflow(ctx context.Context, tx domain.Tx, w workflow.Workflow) (int64, error) {
	fields, nodes, actions, err := workflowJSON(w)
	if err != nil {
		return 0, err
	}
	n, err := s.Q(tx).UpdateWorkflow(ctx, sqlc.UpdateWorkflowParams{
		ID: w.ID, Version: w.Version, Title: w.Title, Description: w.Description, Danger: w.Danger, Resource: w.Resource,
		ResourceType: w.ResourceType, Targets: w.Targets, NearestFirst: w.NearestFirst,
		MaxResponders: int32(w.MaxResponders), Roles: w.Roles, Fields: fields, ResponseMinutes: int32(w.ResponseMinutes),
		Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySms, Banner: w.Banner, Nodes: nodes,
		Status: w.Status, PublishedVersion: int32(w.PublishedVersion), DefinedBy: w.DefinedBy,
		PublishedAt: pgTime(w.PublishedAt), UpdatedAt: w.UpdatedAt, Scope: scopeOf(w), Actions: actions,
	})
	if err != nil {
		return 0, mapErr(err)
	}
	if n == 0 {
		return 0, fmt.Errorf("workflow %s changed meanwhile: %w", w.ID, domain.ErrConflict)
	}
	return w.Version + 1, nil
}

func (s *Store) UpsertPeerWorkflow(ctx context.Context, tx domain.Tx, w workflow.Workflow) error {
	fields, nodes, actions, err := workflowJSON(w)
	if err != nil {
		return err
	}
	_, err = s.Q(tx).UpsertPeerWorkflow(ctx, sqlc.UpsertPeerWorkflowParams{
		ID: w.ID, OriginPeerID: pgUUID(w.OriginPeerID), Code: w.Code, Title: w.Title, Description: w.Description,
		Danger: w.Danger, Resource: w.Resource, ResourceType: w.ResourceType, Targets: w.Targets,
		NearestFirst: w.NearestFirst, MaxResponders: int32(w.MaxResponders), Roles: w.Roles, Fields: fields,
		ResponseMinutes: int32(w.ResponseMinutes), Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySms,
		Banner: w.Banner, Nodes: nodes, Status: w.Status, PublishedVersion: int32(w.PublishedVersion),
		DefinedBy: w.DefinedBy, PublishedAt: pgTime(w.PublishedAt), UpdatedAt: w.UpdatedAt,
		Scope: scopeOf(w), Actions: actions,
	})
	return mapErr(err)
}

func (s *Store) SelfPeer(ctx context.Context, tx domain.Tx) (workflow.Peer, error) {
	p, err := s.Q(tx).GetSelfPeer(ctx)
	if err != nil {
		return workflow.Peer{}, mapErr(err)
	}
	return workflow.Peer{ID: p.ID, NodeID: p.NodeID, Name: p.Name, IsSelf: true, Lat: p.Lat, Lng: p.Lng}, nil
}

func (s *Store) ActivePeers(ctx context.Context, tx domain.Tx) ([]workflow.Peer, error) {
	rows, err := s.Q(tx).ListActivePeers(ctx)
	out := make([]workflow.Peer, len(rows))
	for i, r := range rows {
		out[i] = workflow.Peer{ID: r.ID, NodeID: r.NodeID, Name: r.Name, Lat: r.Lat, Lng: r.Lng}
	}
	return out, mapErr(err)
}

func (s *Store) PeersByIDs(ctx context.Context, tx domain.Tx, ids []uuid.UUID) ([]workflow.Peer, error) {
	rows, err := s.Q(tx).PeersByIDs(ctx, ids)
	out := make([]workflow.Peer, len(rows))
	for i, r := range rows {
		out[i] = workflow.Peer{ID: r.ID, NodeID: r.NodeID, Name: r.Name, IsSelf: r.IsSelf, Lat: r.Lat, Lng: r.Lng}
	}
	return out, mapErr(err)
}

func (s *Store) PeersByNodes(ctx context.Context, tx domain.Tx, nodes []string) ([]workflow.Peer, error) {
	rows, err := s.Q(tx).PeersByNodes(ctx, nodes)
	out := make([]workflow.Peer, len(rows))
	for i, r := range rows {
		out[i] = workflow.Peer{ID: r.ID, NodeID: r.NodeID, Name: r.Name, IsSelf: r.IsSelf, Lat: r.Lat, Lng: r.Lng}
	}
	return out, mapErr(err)
}

func (s *Store) InsertRun(ctx context.Context, tx domain.Tx, r workflow.Run) error {
	values, err := json.Marshal(r.Values)
	if err != nil {
		return err
	}
	return mapErr(s.Q(tx).InsertRun(ctx, sqlc.InsertRunParams{
		ID: r.ID, WorkflowID: r.WorkflowID, WorkflowVersion: int32(r.WorkflowVersion), FromPeerID: r.FromPeerID,
		ToPeerIds: nonNil(r.ToPeerIDs), WaitingPeerIds: nonNil(r.WaitingPeerIDs), Internal: r.Internal, LaunchedBy: pgUUID(r.LaunchedBy), Title: r.Title, Detail: r.Detail, Danger: r.Danger,
		Values: values, Status: r.Status, DueAt: r.DueAt, CreatedAt: r.CreatedAt,
	}))
}

func (s *Store) ListRuns(ctx context.Context, tx domain.Tx) ([]workflow.Run, error) {
	rows, err := s.Q(tx).ListRuns(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]workflow.Run, len(rows))
	for i, r := range rows {
		run := workflow.Run{
			ID: r.ID, WorkflowID: r.WorkflowID, FromPeerID: r.FromPeerID, ToPeerIDs: r.ToPeerIds, Title: r.Title,
			Detail: r.Detail, Danger: r.Danger, Status: r.Status, DueAt: r.DueAt, CreatedAt: r.CreatedAt,
			Outgoing: r.Outgoing, Responder: r.Responder, Note: r.Reason, Internal: r.Internal,
		}
		if r.Responder != "" {
			t := r.AnsweredAt
			run.RespondedAt = &t
		}
		if err := json.Unmarshal(r.Values, &run.Values); err != nil {
			return nil, fmt.Errorf("run %s values: %w", r.ID, err)
		}
		out[i] = run
	}
	return out, nil
}

func (s *Store) RunForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflow.Run, error) {
	r, err := s.Q(tx).GetRunForUpdate(ctx, id)
	if err != nil {
		return workflow.Run{}, mapErr(err)
	}
	run := workflow.Run{
		ID: r.ID, WorkflowID: r.WorkflowID, WorkflowVersion: int(r.WorkflowVersion), FromPeerID: r.FromPeerID,
		ToPeerIDs: r.ToPeerIds, WaitingPeerIDs: r.WaitingPeerIds, LaunchedBy: fromPgUUID(r.LaunchedBy), Title: r.Title, Detail: r.Detail, Danger: r.Danger,
		Status: r.Status, DueAt: r.DueAt, CreatedAt: r.CreatedAt, Outgoing: r.Outgoing, Internal: r.Internal,
	}
	if err := json.Unmarshal(r.Values, &run.Values); err != nil {
		return run, fmt.Errorf("run %s values: %w", r.ID, err)
	}
	return run, nil
}

func (s *Store) SetRunStatus(ctx context.Context, tx domain.Tx, id uuid.UUID, status string, now time.Time) error {
	return mapErr(s.Q(tx).SetRunStatus(ctx, sqlc.SetRunStatusParams{ID: id, Status: status, UpdatedAt: now}))
}

func (s *Store) UpsertResponse(ctx context.Context, tx domain.Tx, r workflow.Response) error {
	var reason *string
	if r.Reason != "" {
		reason = &r.Reason
	}
	return mapErr(s.Q(tx).UpsertRunResponse(ctx, sqlc.UpsertRunResponseParams{
		RunID: r.RunID, PeerID: r.PeerID, Decision: r.Decision, Reason: reason, Responder: r.Responder,
		AnsweredAt: r.AnsweredAt,
	}))
}

func (s *Store) MarkResponseFulfilled(ctx context.Context, tx domain.Tx, runID, peerID uuid.UUID) error {
	return mapErr(s.Q(tx).MarkResponseFulfilled(ctx, sqlc.MarkResponseFulfilledParams{RunID: runID, PeerID: peerID}))
}

func (s *Store) ResponseCounts(ctx context.Context, tx domain.Tx, runID uuid.UUID) (int, int, error) {
	c, err := s.Q(tx).RunResponseCounts(ctx, runID)
	return int(c.Accepted), int(c.Declined), mapErr(err)
}

func (s *Store) AcceptedPeers(ctx context.Context, tx domain.Tx, runID uuid.UUID) ([]string, error) {
	nodes, err := s.Q(tx).AcceptedPeers(ctx, runID)
	return nodes, mapErr(err)
}

func (s *Store) CloseOverdueRuns(ctx context.Context, tx domain.Tx, now time.Time) ([]workflow.Closed, error) {
	rows, err := s.Q(tx).CloseOverdueRuns(ctx, now)
	out := make([]workflow.Closed, len(rows))
	for i, r := range rows {
		out[i] = workflow.Closed{
			ID: r.ID, Title: r.Title, Status: r.Status, LaunchedBy: fromPgUUID(r.LaunchedBy), Outgoing: r.Outgoing,
			EscalateTo: r.EscalateTo,
		}
	}
	return out, mapErr(err)
}

func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func (s *Store) AskNextPeer(ctx context.Context, tx domain.Tx, runID uuid.UUID, at time.Time) (*uuid.UUID, error) {
	id, err := s.Q(tx).AskNextPeer(ctx, sqlc.AskNextPeerParams{ID: runID, UpdatedAt: at})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapErr(err)
	}
	return &id, nil
}

func (s *Store) ClearWaitingPeers(ctx context.Context, tx domain.Tx, runID uuid.UUID) error {
	return mapErr(s.Q(tx).ClearWaitingPeers(ctx, runID))
}

func (s *Store) UnansweredPeers(ctx context.Context, tx domain.Tx, runID uuid.UUID) ([]string, error) {
	nodes, err := s.Q(tx).UnansweredPeers(ctx, runID)
	return nodes, mapErr(err)
}

func (s *Store) Executor(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (string, bool, bool, error) {
	r, err := s.Q(tx).ExecutorOf(ctx, staffID)
	return r.Role, r.NetworkAdmin, r.DepartmentClosed, mapErr(err)
}

func (s *Store) Answered(ctx context.Context, tx domain.Tx, runID, peerID uuid.UUID) (bool, error) {
	_, err := s.Q(tx).RunResponseOf(ctx, sqlc.RunResponseOfParams{RunID: runID, PeerID: peerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, mapErr(err)
}

func (s *Store) InsertRunEvent(ctx context.Context, tx domain.Tx, e workflow.LogEntry) error {
	return mapErr(s.Q(tx).InsertRunEvent(ctx, sqlc.InsertRunEventParams{
		ID: e.ID, RunID: e.RunID, At: e.At, Kind: e.Kind, Hospital: e.Hospital, Actor: e.Actor, Message: e.Message,
	}))
}

func (s *Store) ListRunEvents(ctx context.Context, tx domain.Tx, runID uuid.UUID) ([]workflow.LogEntry, error) {
	rows, err := s.Q(tx).ListRunEvents(ctx, runID)
	out := make([]workflow.LogEntry, len(rows))
	for i, r := range rows {
		out[i] = workflow.LogEntry{ID: r.ID, RunID: r.RunID, At: r.At, Kind: r.Kind, Hospital: r.Hospital, Actor: r.Actor, Message: r.Message}
	}
	return out, mapErr(err)
}

func (s *Store) LocalResourceByCode(ctx context.Context, tx domain.Tx, code string) (uuid.UUID, *int, error) {
	r, err := s.Q(tx).LocalResourceByCode(ctx, code)
	return r.ID, intPtr(r.Quantity), mapErr(err)
}

func (s *Store) LocalPatientByMRN(ctx context.Context, tx domain.Tx, mrn string) (uuid.UUID, error) {
	id, err := s.Q(tx).LocalPatientByMRN(ctx, mrn)
	return id, mapErr(err)
}

func (s *Store) StaffIDsByRole(ctx context.Context, tx domain.Tx, role string) ([]uuid.UUID, error) {
	ids, err := s.Q(tx).StaffIDsByRole(ctx, role)
	return ids, mapErr(err)
}
