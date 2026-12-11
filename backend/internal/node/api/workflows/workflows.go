// Package workflows serves workflow definitions and network requests.
package workflows

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Workflows implements the workflow operations of the generated server.
type Workflows struct{ svc *workflows.Service }

// New returns the handlers.
func New(svc *workflows.Service) *Workflows { return &Workflows{svc: svc} }

func (h *Workflows) ListWorkflows(ctx context.Context, _ gen.ListWorkflowsRequestObject) (gen.ListWorkflowsResponseObject, error) {
	list, err := h.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListWorkflows200JSONResponse, len(list))
	for i, w := range list {
		out[i] = toWorkflow(w)
	}
	return out, nil
}

func (h *Workflows) CreateWorkflowDraft(ctx context.Context, _ gen.CreateWorkflowDraftRequestObject) (gen.CreateWorkflowDraftResponseObject, error) {
	w, err := h.svc.CreateDraft(ctx)
	if err != nil {
		return nil, err
	}
	return gen.CreateWorkflowDraft201JSONResponse(toWorkflow(w)), nil
}

func (h *Workflows) GetWorkflow(ctx context.Context, req gen.GetWorkflowRequestObject) (gen.GetWorkflowResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	w, err := h.svc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.GetWorkflow200JSONResponse(toWorkflow(w)), nil
}

func (h *Workflows) SaveWorkflow(ctx context.Context, req gen.SaveWorkflowRequestObject) (gen.SaveWorkflowResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	d, err := toDraft(*req.Body)
	if err != nil {
		return nil, err
	}
	w, err := h.svc.Save(ctx, id, req.Params.IfMatch, d)
	if err != nil {
		return nil, err
	}
	return gen.SaveWorkflow200JSONResponse(toWorkflow(w)), nil
}

func (h *Workflows) PublishWorkflow(ctx context.Context, req gen.PublishWorkflowRequestObject) (gen.PublishWorkflowResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	w, err := h.svc.Publish(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.PublishWorkflow200JSONResponse(toWorkflow(w)), nil
}

func (h *Workflows) SetWorkflowStatus(ctx context.Context, req gen.SetWorkflowStatusRequestObject) (gen.SetWorkflowStatusResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	w, err := h.svc.SetStatus(ctx, id, string(req.Body.Status))
	if err != nil {
		return nil, err
	}
	return gen.SetWorkflowStatus200JSONResponse(toWorkflow(w)), nil
}

func toWorkflow(w workflows.Workflow) gen.Workflow {
	out := gen.Workflow{
		Id: w.ID.String(), Code: w.Code, Title: w.Title, Description: w.Description, Danger: gen.Danger(w.Danger),
		Resource: w.Resource, ResourceType: gen.WorkflowResourceType(w.ResourceType), Targets: uuids(w.Targets),
		NearestFirst: w.NearestFirst, MaxResponders: w.MaxResponders, Roles: w.Roles,
		Fields: make([]gen.WorkflowField, len(w.Fields)), ResponseMinutes: w.ResponseMinutes, Escalate: w.Escalate,
		EscalateTo: w.EscalateTo, NotifySms: w.NotifySMS, Banner: w.Banner, Status: gen.WorkflowStatus(w.Status),
		DefinedBy: w.Hospital.String(), UpdatedAt: w.UpdatedAt, Runs: w.Runs, Version: w.Version,
		Nodes: make([]gen.FlowNode, len(w.Nodes)),
	}
	if out.Roles == nil {
		out.Roles = []string{}
	}
	for i, f := range w.Fields {
		out.Fields[i] = gen.WorkflowField{Id: f.ID, Label: f.Label, Type: gen.WorkflowFieldType(f.Type), Required: f.Required}
		if len(f.Options) > 0 {
			opts := f.Options
			out.Fields[i].Options = &opts
		}
	}
	for i, n := range w.Nodes {
		out.Nodes[i] = gen.FlowNode{Id: n.ID, Kind: gen.FlowNodeKind(n.Kind), X: float32(n.X), Y: float32(n.Y)}
	}
	return out
}

func toDraft(b gen.Workflow) (workflows.Draft, error) {
	d := workflows.Draft{
		Title: b.Title, Description: b.Description, Danger: string(b.Danger), Resource: b.Resource,
		ResourceType: string(b.ResourceType), NearestFirst: b.NearestFirst, MaxResponders: b.MaxResponders, Roles: b.Roles,
		ResponseMinutes: b.ResponseMinutes, Escalate: b.Escalate, EscalateTo: b.EscalateTo, NotifySMS: b.NotifySms,
		Banner: b.Banner, Fields: make([]workflows.Field, len(b.Fields)), Nodes: make([]workflows.Node, len(b.Nodes)),
	}
	targets, err := parseIDs("targets", b.Targets)
	if err != nil {
		return d, err
	}
	d.Targets = targets
	for i, f := range b.Fields {
		d.Fields[i] = workflows.Field{ID: f.Id, Label: f.Label, Type: string(f.Type), Required: f.Required}
		if f.Options != nil {
			d.Fields[i].Options = *f.Options
		}
	}
	for i, n := range b.Nodes {
		d.Nodes[i] = workflows.Node{ID: n.Id, Kind: string(n.Kind), X: float64(n.X), Y: float64(n.Y)}
	}
	return d, nil
}

func parseIDs(field string, in []string) ([]uuid.UUID, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]uuid.UUID, len(in))
	for i, s := range in {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, domain.Invalid(field, "Use hospital ids")
		}
		out[i] = id
	}
	return out, nil
}

func uuids(in []uuid.UUID) []string {
	out := make([]string, len(in))
	for i, id := range in {
		out[i] = id.String()
	}
	return out
}
