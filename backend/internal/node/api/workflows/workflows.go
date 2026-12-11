package workflows

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/workflow"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type Workflows struct{ svc *workflow.Service }

func New(svc *workflow.Service) *Workflows { return &Workflows{svc: svc} }

func (h *Workflows) ListWorkflows(ctx context.Context, _ gen.ListWorkflowsRequestObject) (gen.ListWorkflowsResponseObject, error) {
	ws, err := h.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListWorkflows200JSONResponse, len(ws))
	for i, w := range ws {
		out[i] = toWorkflow(w)
	}
	return out, nil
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

func (h *Workflows) CreateWorkflowDraft(ctx context.Context, _ gen.CreateWorkflowDraftRequestObject) (gen.CreateWorkflowDraftResponseObject, error) {
	w, err := h.svc.CreateDraft(ctx)
	if err != nil {
		return nil, err
	}
	return gen.CreateWorkflowDraft201JSONResponse(toWorkflow(w)), nil
}

func (h *Workflows) SaveWorkflow(ctx context.Context, req gen.SaveWorkflowRequestObject) (gen.SaveWorkflowResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	in, err := fromWorkflow(*req.Body)
	if err != nil {
		return nil, err
	}
	w, err := h.svc.Save(ctx, id, req.Params.IfMatch, in)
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

func (h *Workflows) ExecuteWorkflow(ctx context.Context, req gen.ExecuteWorkflowRequestObject) (gen.ExecuteWorkflowResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	var targets []uuid.UUID
	if req.Body.Targets != nil {
		if targets, err = parseIDs(*req.Body.Targets); err != nil {
			return nil, err
		}
	}
	r, err := h.svc.Execute(ctx, id, req.Body.Values, targets)
	if err != nil {
		return nil, err
	}
	return gen.ExecuteWorkflow201JSONResponse(toRequest(r)), nil
}

func (h *Workflows) ListRequests(ctx context.Context, _ gen.ListRequestsRequestObject) (gen.ListRequestsResponseObject, error) {
	rs, err := h.svc.ListRequests(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListRequests200JSONResponse, len(rs))
	for i, r := range rs {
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

func parseIDs(ss []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(ss))
	for i, s := range ss {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, domain.Invalid("targets", "Use hospital ids")
		}
		out[i] = id
	}
	return out, nil
}

func ids(us []uuid.UUID) []string {
	out := make([]string, len(us))
	for i, u := range us {
		out[i] = u.String()
	}
	return out
}

func toWorkflow(w workflow.Workflow) gen.Workflow {
	out := gen.Workflow{
		Id: w.ID.String(), Code: w.Code, Title: w.Title, Description: w.Description, Danger: gen.Danger(w.Danger),
		Resource: w.Resource, ResourceType: gen.WorkflowResourceType(w.ResourceType), Targets: ids(w.Targets),
		NearestFirst: w.NearestFirst, MaxResponders: w.MaxResponders, Roles: w.Roles,
		Fields: make([]gen.WorkflowField, len(w.Fields)), ResponseMinutes: w.ResponseMinutes, Escalate: w.Escalate,
		EscalateTo: w.EscalateTo, NotifySms: w.NotifySms, Banner: w.Banner, Status: gen.WorkflowStatus(w.Status),
		DefinedBy: w.DefinedBy, HospitalId: w.HospitalID.String(), Own: w.Own(), UpdatedAt: w.UpdatedAt, Runs: w.Runs,
		Version: int(w.Version), PublishedVersion: w.PublishedVersion, Nodes: make([]gen.FlowNode, len(w.Nodes)),
		Scope: gen.WorkflowScope(w.Scope), Actions: make([]gen.WorkflowAction, len(w.Actions)),
	}
	for i, a := range w.Actions {
		out.Actions[i] = gen.WorkflowAction{
			Id: a.ID, On: gen.WorkflowActionOn(a.On), Kind: gen.WorkflowActionKind(a.Kind), Op: opt(a.Op), Resource: opt(a.Resource),
			Patient: opt(a.Patient), Field: opt(a.Field), Table: opt(a.Table), Row: opt(a.Row), Value: opt(a.Value),
			Role: opt(a.Role), Message: opt(a.Message),
		}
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

func fromWorkflow(b gen.Workflow) (workflow.Workflow, error) {
	targets, err := parseIDs(b.Targets)
	if err != nil {
		return workflow.Workflow{}, err
	}
	w := workflow.Workflow{
		Title: b.Title, Description: b.Description, Danger: string(b.Danger), Resource: b.Resource,
		ResourceType: string(b.ResourceType), Targets: targets, NearestFirst: b.NearestFirst,
		MaxResponders: b.MaxResponders, Roles: b.Roles, ResponseMinutes: b.ResponseMinutes, Escalate: b.Escalate,
		EscalateTo: b.EscalateTo, NotifySms: b.NotifySms, Banner: b.Banner,
		Fields: make([]workflow.Field, len(b.Fields)), Nodes: make([]workflow.Node, len(b.Nodes)),
		Scope: string(b.Scope), Actions: make([]workflow.Action, len(b.Actions)),
	}
	for i, a := range b.Actions {
		w.Actions[i] = workflow.Action{
			ID: a.Id, On: string(a.On), Kind: string(a.Kind), Op: val(a.Op), Resource: val(a.Resource), Patient: val(a.Patient),
			Field: val(a.Field), Table: val(a.Table), Row: val(a.Row), Value: val(a.Value), Role: val(a.Role), Message: val(a.Message),
		}
	}
	for i, f := range b.Fields {
		w.Fields[i] = workflow.Field{ID: f.Id, Label: f.Label, Type: string(f.Type), Required: f.Required}
		if f.Options != nil {
			w.Fields[i].Options = *f.Options
		}
	}
	for i, n := range b.Nodes {
		w.Nodes[i] = workflow.Node{ID: n.Id, Kind: string(n.Kind), X: float64(n.X), Y: float64(n.Y)}
	}
	return w, nil
}

func toRequest(r workflow.Run) gen.NetworkRequest {
	dir := gen.Incoming
	if r.Outgoing {
		dir = gen.Outgoing
	}
	out := gen.NetworkRequest{
		Id: r.ID.String(), WorkflowId: r.WorkflowID.String(), Title: r.Title, Detail: r.Detail,
		Danger: gen.Danger(r.Danger), Direction: dir, FromHospitalId: r.FromPeerID.String(),
		ToHospitalIds: ids(r.ToPeerIDs), Status: gen.RequestStatus(r.Status), CreatedAt: r.CreatedAt, DueAt: r.DueAt,
		Values: r.Values, RespondedAt: r.RespondedAt, Internal: r.Internal,
	}
	if out.Values == nil {
		out.Values = map[string]string{}
	}
	if r.Responder != "" {
		resp := r.Responder
		out.Responder = &resp
	}
	if r.Note != "" {
		note := r.Note
		out.Note = &note
	}
	return out
}

func (h *Workflows) GetRequestLog(ctx context.Context, req gen.GetRequestLogRequestObject) (gen.GetRequestLogResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	log, err := h.svc.Log(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make(gen.GetRequestLog200JSONResponse, len(log))
	for i, e := range log {
		out[i] = gen.RunLogEntry{Id: e.ID.String(), At: e.At, Kind: e.Kind, Hospital: e.Hospital, Actor: e.Actor, Message: e.Message}
	}
	return out, nil
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func val(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
