// Package federated serves the federated learning endpoints (tag federated).
package federated

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/federated"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type Federated struct{ svc *federated.Service }

func New(svc *federated.Service) *Federated { return &Federated{svc: svc} }

func (h *Federated) GetFederatedOverview(ctx context.Context, _ gen.GetFederatedOverviewRequestObject) (gen.GetFederatedOverviewResponseObject, error) {
	o, err := h.svc.Overview(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.FederatedOverview{Trainer: toTrainer(o.Trainer), Capabilities: make([]gen.FederatedCapability, len(o.Capabilities))}
	for i, c := range o.Capabilities {
		out.Capabilities[i] = gen.FederatedCapability{
			HospitalId: c.PeerID.String(), Node: c.Node, Hospital: c.Hospital, Self: c.Self, Task: c.Task,
			ModelKind: gen.FederatedModelKind(c.ModelKind), TrainerVersion: c.TrainerVersion, Samples: c.NSamples,
			PublishedAt: c.PublishedAt,
		}
	}
	return gen.GetFederatedOverview200JSONResponse(out), nil
}

func (h *Federated) ListFederatedSessions(ctx context.Context, _ gen.ListFederatedSessionsRequestObject) (gen.ListFederatedSessionsResponseObject, error) {
	list, err := h.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListFederatedSessions200JSONResponse, len(list))
	for i, s := range list {
		out[i] = toSession(s)
	}
	return out, nil
}

func (h *Federated) GetFederatedSession(ctx context.Context, req gen.GetFederatedSessionRequestObject) (gen.GetFederatedSessionResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	d, err := h.svc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	out := gen.FederatedSessionDetail{
		Session:      toSession(d.Session),
		Participants: make([]gen.FederatedParticipant, len(d.Participants)),
		Models:       make([]gen.FederatedRoundModel, len(d.Models)),
		Updates:      make([]gen.FederatedUpdate, len(d.Updates)),
		Jobs:         make([]gen.FederatedJob, len(d.Jobs)),
	}
	for i, p := range d.Participants {
		out.Participants[i] = gen.FederatedParticipant{
			HospitalId: p.PeerID.String(), Node: p.Node, Hospital: p.Name, Self: p.Self, Samples: p.NSamples,
			LastRound: p.LastRound,
		}
	}
	for i, m := range d.Models {
		metrics := m.Metrics
		if metrics == nil {
			metrics = map[string]any{}
		}
		rm := gen.FederatedRoundModel{Id: m.ID.String(), Round: m.Round, Final: m.IsFinal, Metrics: metrics, CreatedAt: m.CreatedAt}
		if v, ok := metrics["holdout_auc"].(float64); ok {
			rm.HoldoutAuc = &v
		}
		out.Models[i] = rm
	}
	for i, u := range d.Updates {
		out.Updates[i] = gen.FederatedUpdate{Node: u.Node, Round: u.Round, Samples: u.NSamples, ReceivedAt: u.ReceivedAt}
	}
	for i, j := range d.Jobs {
		out.Jobs[i] = gen.FederatedJob{
			Id: j.ID.String(), Command: gen.FederatedJobCommand(j.Command), Status: gen.FederatedJobStatus(j.Status),
			ExitCode: j.ExitCode, LogTail: j.LogTail, Error: j.Error, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
		}
	}
	return gen.GetFederatedSession200JSONResponse(out), nil
}

func (h *Federated) CancelFederatedSession(ctx context.Context, req gen.CancelFederatedSessionRequestObject) (gen.CancelFederatedSessionResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	s, err := h.svc.Cancel(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.CancelFederatedSession200JSONResponse(toSession(s)), nil
}

func (h *Federated) ListPatientPredictions(ctx context.Context, req gen.ListPatientPredictionsRequestObject) (gen.ListPatientPredictionsResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	list, err := h.svc.PatientPredictions(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListPatientPredictions200JSONResponse, len(list))
	for i, p := range list {
		out[i] = gen.PatientPrediction{
			Task: p.Task, Score: p.Score, SessionId: p.SessionID.String(), Title: p.Title,
			ModelKind: gen.FederatedModelKind(p.ModelKind), Round: p.Round, ComputedAt: p.ComputedAt,
		}
	}
	return out, nil
}

func toTrainer(t federated.TrainerInfo) gen.FederatedTrainer {
	out := gen.FederatedTrainer{
		Available: t.Available, Version: t.Version, Tasks: t.Tasks,
		ModelKinds: make([]gen.FederatedModelKind, len(t.ModelKinds)),
	}
	if out.Tasks == nil {
		out.Tasks = []string{}
	}
	for i, k := range t.ModelKinds {
		out.ModelKinds[i] = gen.FederatedModelKind(k)
	}
	if t.Error != "" {
		out.Error = &t.Error
	}
	if !t.CheckedAt.IsZero() {
		out.CheckedAt = &t.CheckedAt
	}
	return out
}

func toSession(s federated.Session) gen.FederatedSession {
	c := s.Comparison
	out := gen.FederatedSession{
		Id: s.ID.String(), Title: s.Title, Coordinator: s.Coordinator, CoordinatorNode: s.CoordinatorNode, Own: s.Own(),
		Task: s.Task, ModelKind: gen.FederatedModelKind(s.ModelKind), Protocol: gen.FederatedSessionProtocol(s.Protocol),
		Rounds: s.Rounds, CurrentRound: s.CurrentRound, RoundDeadline: s.RoundDeadline,
		Status: gen.FederatedSessionStatus(s.Status), TrainerVersion: s.TrainerVersion, CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
		Comparison: gen.FederatedComparison{
			AloneHoldoutAuc: c.AloneHoldoutAUC, AloneTestAuc: c.AloneTestAUC, FederatedHoldoutAuc: c.FederatedHoldoutAUC,
			FederatedTestAuc: c.FederatedTestAUC, Predicted: c.Predicted,
		},
	}
	if c.Error != "" {
		out.Comparison.Error = &c.Error
	}
	if s.FailureReason != "" {
		r := gen.FederatedSessionFailureReason(s.FailureReason)
		out.FailureReason = &r
	}
	if s.Status != federated.StatusTraining {
		out.RoundDeadline = nil
	}
	return out
}
