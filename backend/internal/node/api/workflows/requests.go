package workflows

import (
	"context"
	"maps"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// noteKey is where a request shows the answer's note, as the web reads it.
const noteKey = "response"

func (h *Workflows) ExecuteWorkflow(ctx context.Context, req gen.ExecuteWorkflowRequestObject) (gen.ExecuteWorkflowResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	in := workflows.Launch{Values: req.Body.Values}
	if req.Body.Targets != nil {
		if in.Targets, err = parseIDs("targets", *req.Body.Targets); err != nil {
			return nil, err
		}
	}
	r, err := h.svc.Launch(ctx, id, in)
	if err != nil {
		return nil, err
	}
	return gen.ExecuteWorkflow201JSONResponse(toRequest(r)), nil
}

func (h *Workflows) ListRequests(ctx context.Context, _ gen.ListRequestsRequestObject) (gen.ListRequestsResponseObject, error) {
	list, err := h.svc.Requests(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListRequests200JSONResponse, len(list))
	for i, r := range list {
		out[i] = toRequest(r)
	}
	return out, nil
}

func (h *Workflows) RespondToRequest(ctx context.Context, req gen.RespondToRequestRequestObject) (gen.RespondToRequestResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	note := ""
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	r, err := h.svc.Respond(ctx, id, string(req.Body.Status), note)
	if err != nil {
		return nil, err
	}
	return gen.RespondToRequest200JSONResponse(toRequest(r)), nil
}

func (h *Workflows) FulfilRequest(ctx context.Context, req gen.FulfilRequestRequestObject) (gen.FulfilRequestResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	r, err := h.svc.Fulfil(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.FulfilRequest200JSONResponse(toRequest(r)), nil
}

func toRequest(r workflows.Request) gen.NetworkRequest {
	values := maps.Clone(r.Values)
	if values == nil {
		values = map[string]string{}
	}
	if r.Note != "" {
		values[noteKey] = r.Note
	}
	return gen.NetworkRequest{
		Id: r.ID.String(), WorkflowId: r.WorkflowID.String(), Title: r.Title, Detail: r.Detail,
		Danger: gen.Danger(r.Danger), Direction: gen.NetworkRequestDirection(r.Direction),
		FromHospitalId: r.FromPeerID.String(), ToHospitalIds: uuids(r.ToPeerIDs), Values: values,
		Status: gen.RequestStatus(r.Shown), DueAt: r.DueAt, CreatedAt: r.CreatedAt,
		Responder: r.Responder, RespondedAt: r.RespondedAt,
	}
}
