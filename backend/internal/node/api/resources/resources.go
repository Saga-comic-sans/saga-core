// Package resources serves the resources operations: the department list with
// its KPIs, adding and updating resources, sharing and loans.
package resources

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Resources implements the resources part of gen.StrictServerInterface.
type Resources struct{ svc *resources.Service }

// New returns the resources handler.
func New(svc *resources.Service) *Resources { return &Resources{svc: svc} }

// ListResources implements gen.StrictServerInterface.
func (h *Resources) ListResources(ctx context.Context, req gen.ListResourcesRequestObject) (gen.ListResourcesResponseObject, error) {
	s, err := h.svc.List(ctx, req.Dept)
	if err != nil {
		return nil, err
	}
	out := gen.ListResources200JSONResponse{Items: make([]gen.Resource, len(s.Items))}
	for i, r := range s.Items {
		out.Items[i] = toResource(r)
	}
	k := s.KPIs
	out.Kpis.BedsFree, out.Kpis.BedsTotal = k.BedsFree, k.BedsTotal
	out.Kpis.VentilatorsFree, out.Kpis.VentilatorsTotal = k.VentilatorsFree, k.VentilatorsTotal
	out.Kpis.ONeg, out.Kpis.ONegThreshold = k.ONeg, k.ONegThreshold
	out.Kpis.Shared, out.Kpis.OnLoan = k.Shared, k.OnLoan
	return out, nil
}

// CreateResource implements gen.StrictServerInterface.
func (h *Resources) CreateResource(ctx context.Context, req gen.CreateResourceRequestObject) (gen.CreateResourceResponseObject, error) {
	b := req.Body
	r, err := h.svc.Create(ctx, resources.NewResource{
		Name: b.Name, Type: string(b.Type), Location: b.Location, DepartmentID: b.DepartmentId, Quantity: b.Quantity, Shared: b.Shared,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateResource201JSONResponse(toResource(r)), nil
}

// UpdateResource implements gen.StrictServerInterface.
func (h *Resources) UpdateResource(ctx context.Context, req gen.UpdateResourceRequestObject) (gen.UpdateResourceResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	b := req.Body
	p := resources.Patch{Location: b.Location, Sub: b.Sub, Quantity: b.Quantity}
	if b.Status != nil {
		st := string(*b.Status)
		p.Status = &st
	}
	r, err := h.svc.Update(ctx, id, req.Params.IfMatch, p)
	if err != nil {
		return nil, err
	}
	return gen.UpdateResource200JSONResponse(toResource(r)), nil
}

// SetResourceShared implements gen.StrictServerInterface.
func (h *Resources) SetResourceShared(ctx context.Context, req gen.SetResourceSharedRequestObject) (gen.SetResourceSharedResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	r, err := h.svc.SetShared(ctx, id, req.Body.Shared)
	if err != nil {
		return nil, err
	}
	return gen.SetResourceShared200JSONResponse(toResource(r)), nil
}

// CreateLoan implements gen.StrictServerInterface.
func (h *Resources) CreateLoan(ctx context.Context, req gen.CreateLoanRequestObject) (gen.CreateLoanResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	b := req.Body
	hospital, err := uuid.Parse(b.HospitalId)
	if err != nil {
		return nil, domain.Invalid("hospitalId", "Use a hospital id")
	}
	in := resources.NewLoan{HospitalID: hospital, Quantity: b.Quantity, DueAt: b.DueAt}
	if b.RunId != nil {
		run, err := uuid.Parse(*b.RunId)
		if err != nil {
			return nil, domain.Invalid("runId", "Use a run id")
		}
		in.RunID = &run
	}
	l, err := h.svc.Lend(ctx, id, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateLoan201JSONResponse(toLoan(l)), nil
}

// ReturnLoan implements gen.StrictServerInterface.
func (h *Resources) ReturnLoan(ctx context.Context, req gen.ReturnLoanRequestObject) (gen.ReturnLoanResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	l, err := h.svc.Return(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.ReturnLoan200JSONResponse(toLoan(l)), nil
}

func toResource(r resources.Resource) gen.Resource {
	level, label := r.Level()
	out := gen.Resource{
		Id: r.ID.String(), Code: r.Code, Name: r.Name, Sub: r.Sub, Type: gen.ResourceType(r.Type), Group: r.Group,
		Location: r.Location, Status: gen.ResourceStatus(r.Status), Level: float32(level), LevelLabel: label,
		Quantity: r.Quantity, Threshold: r.Threshold, Shared: r.Shared, DepartmentId: r.DepartmentID,
		UpdatedAt: r.UpdatedAt, Version: r.Version,
	}
	if r.LoanedTo != nil {
		s := r.LoanedTo.String()
		out.LoanedTo = &s
	}
	return out
}

func toLoan(l resources.Loan) gen.Loan {
	out := gen.Loan{
		Id: l.ID.String(), ResourceId: l.ResourceID.String(), HospitalId: l.HospitalID.String(), Quantity: l.Quantity,
		DueAt: l.DueAt, ReturnedAt: l.ReturnedAt,
	}
	if l.RunID != nil {
		s := l.RunID.String()
		out.RunId = &s
	}
	return out
}
