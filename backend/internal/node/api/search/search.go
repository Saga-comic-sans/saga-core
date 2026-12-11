package search

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/search"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type Palette struct{ svc *search.Service }

func New(svc *search.Service) *Palette { return &Palette{svc: svc} }

func (h *Palette) Search(ctx context.Context, req gen.SearchRequestObject) (gen.SearchResponseObject, error) {
	hits, err := h.svc.Search(ctx, req.Params.Q, req.Params.Dept)
	if err != nil {
		return nil, err
	}
	out := make(gen.Search200JSONResponse, len(hits))
	for i, x := range hits {
		out[i] = gen.SearchHit{Id: x.ID, Group: gen.SearchHitGroup(x.Group), Title: x.Title, Detail: x.Detail, Href: x.Href, Kind: gen.SearchHitKind(x.Kind)}
	}
	return out, nil
}

func (h *Palette) RequestAccess(ctx context.Context, req gen.RequestAccessRequestObject) (gen.RequestAccessResponseObject, error) {
	hid, err := uuid.Parse(req.Body.HospitalId)
	if err != nil {
		return nil, domain.Invalid("hospitalId", "Not a hospital id")
	}
	r, err := h.svc.RequestAccess(ctx, search.NewAccess{HospitalID: hid, PatientRef: req.Body.PatientRef, Reason: req.Body.Reason})
	if err != nil {
		return nil, err
	}
	return gen.RequestAccess202JSONResponse{Id: r.ID.String(), Status: gen.AccessRequestStatus(r.Status), CreatedAt: r.CreatedAt}, nil
}
