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

func toRun(r sqlc.WorkflowRun) (workflows.Run, error) {
	out := workflows.Run{
		ID: r.ID, WorkflowID: r.WorkflowID, WorkflowVersion: int(r.WorkflowVersion), FromPeerID: r.FromPeerID,
		ToPeerIDs: r.ToPeerIds, LaunchedBy: fromPgUUID(r.LaunchedBy), Title: r.Title, Detail: r.Detail, Danger: r.Danger,
		Status: r.Status, DueAt: r.DueAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		MaxResponders: int(r.MaxResponders), Version: int(r.Version),
	}
	if err := json.Unmarshal(r.Values, &out.Values); err != nil {
		return out, fmt.Errorf("run %s values: %w", r.ID, err)
	}
	if out.Values == nil {
		out.Values = map[string]string{}
	}
	return out, nil
}

func toResponse(r sqlc.RunResponse) workflows.Response {
	out := workflows.Response{PeerID: r.PeerID, Decision: r.Decision, Responder: r.Responder, AnsweredAt: r.AnsweredAt}
	if r.Reason != nil {
		out.Reason = *r.Reason
	}
	return out
}

// withResponses converts runs and attaches their responses, in answer order.
func (s *Store) withResponses(ctx context.Context, tx domain.Tx, rows []sqlc.WorkflowRun) ([]workflows.Run, error) {
	out := make([]workflows.Run, len(rows))
	ids := make([]uuid.UUID, len(rows))
	at := make(map[uuid.UUID]int, len(rows))
	for i, r := range rows {
		run, err := toRun(r)
		if err != nil {
			return nil, err
		}
		out[i], ids[i], at[r.ID] = run, r.ID, i
	}
	if len(rows) == 0 {
		return out, nil
	}
	answers, err := s.Q(tx).ListRunResponses(ctx, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, a := range answers {
		i := at[a.RunID]
		out[i].Responses = append(out[i].Responses, toResponse(a))
	}
	return out, nil
}

func (s *Store) ListRuns(ctx context.Context, tx domain.Tx, limit int) ([]workflows.Run, error) {
	rows, err := s.Q(tx).ListRuns(ctx, int32(limit))
	if err != nil {
		return nil, mapErr(err)
	}
	return s.withResponses(ctx, tx, rows)
}

func (s *Store) RunForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflows.Run, error) {
	if err := s.Q(tx).LockRun(ctx, id); err != nil {
		return workflows.Run{}, mapErr(err)
	}
	r, err := s.Q(tx).GetRun(ctx, id)
	if err != nil {
		return workflows.Run{}, mapErr(err)
	}
	runs, err := s.withResponses(ctx, tx, []sqlc.WorkflowRun{r})
	if err != nil {
		return workflows.Run{}, err
	}
	return runs[0], nil
}

func (s *Store) InsertRun(ctx context.Context, tx domain.Tx, r workflows.Run) (bool, error) {
	values := r.Values
	if values == nil {
		values = map[string]string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return false, err
	}
	to := r.ToPeerIDs
	if to == nil {
		to = []uuid.UUID{}
	}
	n, err := s.Q(tx).InsertRun(ctx, sqlc.InsertRunParams{
		ID: r.ID, WorkflowID: r.WorkflowID, WorkflowVersion: int32(r.WorkflowVersion), FromPeerID: r.FromPeerID,
		ToPeerIds: to, LaunchedBy: pgUUID(r.LaunchedBy), Title: r.Title, Detail: r.Detail, Danger: r.Danger,
		Values: raw, Status: r.Status, DueAt: r.DueAt, MaxResponders: int32(r.MaxResponders), CreatedAt: r.CreatedAt,
	})
	return n > 0, mapErr(err)
}

func (s *Store) InsertRunResponse(ctx context.Context, tx domain.Tx, runID uuid.UUID, a workflows.Response) (bool, error) {
	var reason *string
	if a.Reason != "" {
		reason = &a.Reason
	}
	n, err := s.Q(tx).InsertRunResponse(ctx, sqlc.InsertRunResponseParams{
		RunID: runID, PeerID: a.PeerID, Decision: a.Decision, Reason: reason, Responder: a.Responder,
		AnsweredAt: a.AnsweredAt,
	})
	return n > 0, mapErr(err)
}

func (s *Store) SaveRunStatus(ctx context.Context, tx domain.Tx, r workflows.Run, at time.Time) (int, error) {
	n, err := s.Q(tx).UpdateRunStatus(ctx, sqlc.UpdateRunStatusParams{
		ID: r.ID, Version: int64(r.Version), Status: r.Status, UpdatedAt: at,
	})
	if err != nil {
		return 0, mapErr(err)
	}
	if n == 0 {
		return 0, fmt.Errorf("run %s changed meanwhile: %w", r.ID, domain.ErrConflict)
	}
	return r.Version + 1, nil
}
