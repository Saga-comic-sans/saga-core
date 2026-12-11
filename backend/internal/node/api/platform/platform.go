// Package platform serves the platform operations: health, hospitals,
// settings, the audit log and the demo reset.
package platform

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Platform implements the platform part of gen.StrictServerInterface.
type Platform struct {
	svc    *platform.Service
	clock  domain.Clock
	health func(ctx context.Context) error // nil when every dependency is up
}

// New returns the platform handler; health checks the node's dependencies.
func New(svc *platform.Service, clock domain.Clock, health func(ctx context.Context) error) *Platform {
	return &Platform{svc: svc, clock: clock, health: health}
}

// GetHealth implements gen.StrictServerInterface.
func (h *Platform) GetHealth(ctx context.Context, _ gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	if err := h.health(ctx); err != nil {
		return gen.GetHealth503JSONResponse{Error: "unavailable", Message: "A dependency of this node is down"}, nil
	}
	return gen.GetHealth200JSONResponse{Status: "ok"}, nil
}

// ListHospitals implements gen.StrictServerInterface.
func (h *Platform) ListHospitals(ctx context.Context, _ gen.ListHospitalsRequestObject) (gen.ListHospitalsResponseObject, error) {
	list, err := h.svc.ListHospitals(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListHospitals200JSONResponse, len(list))
	for i, x := range list {
		out[i] = h.toHospital(x)
	}
	return out, nil
}

// GetHospital implements gen.StrictServerInterface.
func (h *Platform) GetHospital(ctx context.Context, req gen.GetHospitalRequestObject) (gen.GetHospitalResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	x, err := h.svc.GetHospital(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.GetHospital200JSONResponse(h.toHospital(x)), nil
}

func (h *Platform) toHospital(x platform.Hospital) gen.Hospital {
	out := gen.Hospital{
		Id: x.ID.String(), Node: x.Node, Name: x.Name, City: x.City, Wilaya: x.Wilaya,
		Lat: float32(x.Lat), Lng: float32(x.Lng), Status: gen.NodeStatus(x.Status), LatencyMs: x.LatencyMs,
		LastSyncMin: x.LastSyncMin(h.clock.Now()), ONegUnits: x.ONegUnits, Ventilators: x.Ventilators,
		SharedResources: x.SharedResources, SharedWorkflows: x.SharedWorkflows, Departments: x.Departments,
	}
	out.Beds.Free, out.Beds.Total = x.BedsFree, x.BedsTotal
	if x.SyncProgress != nil {
		p := float32(*x.SyncProgress)
		out.SyncProgress = &p
	}
	return out
}

// GetSettings implements gen.StrictServerInterface.
func (h *Platform) GetSettings(ctx context.Context, _ gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	s, err := h.svc.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSettings200JSONResponse(toSettings(s)), nil
}

// UpdateSettings implements gen.StrictServerInterface. notifyCritical is
// always on and ignored; node settings carry no version, so If-Match is not checked.
func (h *Platform) UpdateSettings(ctx context.Context, req gen.UpdateSettingsRequestObject) (gen.UpdateSettingsResponseObject, error) {
	b := req.Body
	p := platform.SettingsPatch{
		HospitalName: b.HospitalName, Node: b.Node, SyncIntervalSec: b.SyncIntervalSec, ShareByDefault: b.ShareByDefault,
		OfflineMode: b.OfflineMode, NotifyRequests: b.NotifyRequests, NotifyRecords: b.NotifyRecords,
	}
	if b.Digest != nil {
		d := string(*b.Digest)
		p.Digest = &d
	}
	s, err := h.svc.UpdateSettings(ctx, p)
	if err != nil {
		return nil, err
	}
	return gen.UpdateSettings200JSONResponse(toSettings(s)), nil
}

func toSettings(s platform.Settings) gen.Settings {
	return gen.Settings{
		HospitalName: s.HospitalName, Node: s.Node, SyncIntervalSec: s.SyncIntervalSec, ShareByDefault: s.ShareByDefault,
		OfflineMode: s.OfflineMode, NotifyCritical: true, NotifyRequests: s.NotifyRequests, NotifyRecords: s.NotifyRecords,
		Digest: gen.SettingsDigest(s.Digest),
	}
}

// ListAudit implements gen.StrictServerInterface.
func (h *Platform) ListAudit(ctx context.Context, req gen.ListAuditRequestObject) (gen.ListAuditResponseObject, error) {
	page, size := 1, 10
	if req.Params.Page != nil {
		page = *req.Params.Page
	}
	if req.Params.PageSize != nil {
		size = *req.Params.PageSize
	}
	rows, total, err := h.svc.ListAudit(ctx, page, size)
	if err != nil {
		return nil, err
	}
	out := gen.ListAudit200JSONResponse{Rows: make([]gen.AuditEntry, len(rows)), Total: total}
	for i, r := range rows {
		out.Rows[i] = gen.AuditEntry{Id: r.ID.String(), Actor: r.ActorName, Action: r.Action, Target: r.Target, At: r.At, Node: r.Node}
	}
	return out, nil
}

// VerifyAudit implements gen.StrictServerInterface.
func (h *Platform) VerifyAudit(ctx context.Context, _ gen.VerifyAuditRequestObject) (gen.VerifyAuditResponseObject, error) {
	broken, err := h.svc.VerifyAudit(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.VerifyAudit200JSONResponse{Valid: broken == nil}
	if broken != nil {
		id := broken.String()
		out.BrokenAt = &id
	}
	return out, nil
}

// ResetDemoData implements gen.StrictServerInterface.
func (h *Platform) ResetDemoData(ctx context.Context, _ gen.ResetDemoDataRequestObject) (gen.ResetDemoDataResponseObject, error) {
	if err := h.svc.Reset(ctx); err != nil {
		return nil, err
	}
	return gen.ResetDemoData204Response{}, nil
}
