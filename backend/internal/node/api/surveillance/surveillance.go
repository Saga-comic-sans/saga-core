// Package surveillance serves the outbreak surveillance operations: alerts,
// signals and the manual scan. Handlers decode, call the domain and map.
package surveillance

import (
	"context"
	"slices"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/surveillance"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Surveillance implements the surveillance part of gen.StrictServerInterface.
type Surveillance struct {
	svc *surveillance.Service
}

// New returns the surveillance handlers.
func New(svc *surveillance.Service) *Surveillance { return &Surveillance{svc: svc} }

// ListSurveillanceAlerts implements gen.StrictServerInterface.
func (h *Surveillance) ListSurveillanceAlerts(ctx context.Context, req gen.ListSurveillanceAlertsRequestObject) (gen.ListSurveillanceAlertsResponseObject, error) {
	liveOnly := req.Params.State == nil || *req.Params.State == "live"
	list, err := h.svc.ListAlerts(ctx, liveOnly)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListSurveillanceAlerts200JSONResponse, len(list))
	for i, a := range list {
		out[i] = toAlert(a)
	}
	return out, nil
}

// UpdateSurveillanceAlert implements gen.StrictServerInterface.
func (h *Surveillance) UpdateSurveillanceAlert(ctx context.Context, req gen.UpdateSurveillanceAlertRequestObject) (gen.UpdateSurveillanceAlertResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound // a malformed id cannot name a row
	}
	if req.Body == nil {
		return nil, domain.Invalid("status", "Required")
	}
	a, err := h.svc.SetStatus(ctx, id, req.Params.IfMatch, string(req.Body.Status))
	if err != nil {
		return nil, err
	}
	return gen.UpdateSurveillanceAlert200JSONResponse(toAlert(a)), nil
}

// ListSurveillanceSignals implements gen.StrictServerInterface.
func (h *Surveillance) ListSurveillanceSignals(ctx context.Context, _ gen.ListSurveillanceSignalsRequestObject) (gen.ListSurveillanceSignalsResponseObject, error) {
	sigs, err := h.svc.Signals(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListSurveillanceSignals200JSONResponse, len(sigs))
	for i, s := range sigs {
		o := gen.SurveillanceSignal{
			Syndrome: gen.Syndrome(s.Syndrome), Level: gen.SurveillanceSignalLevel(s.Latest.Level), Observed: s.Latest.Observed,
			Expected: float32(s.Latest.Expected), Score: float32(s.Latest.Score),
		}
		// Grow gives zero points of the generated element type.
		o.Points = slices.Grow(o.Points, len(s.Points))[:len(s.Points)]
		for j, p := range s.Points {
			o.Points[j].End, o.Points[j].Admissions = p.End, p.Admissions
			o.Points[j].Expected, o.Points[j].Threshold = f32(p.Expected), f32(p.Threshold)
		}
		out[i] = o
	}
	return out, nil
}

// ScanSurveillance implements gen.StrictServerInterface.
func (h *Surveillance) ScanSurveillance(ctx context.Context, _ gen.ScanSurveillanceRequestObject) (gen.ScanSurveillanceResponseObject, error) {
	r, err := h.svc.ScanNow(ctx)
	if err != nil {
		return nil, err
	}
	return gen.ScanSurveillance200JSONResponse{Opened: r.Opened, Updated: r.Updated, Resolved: r.Resolved, ScannedAt: r.At}, nil
}

func toAlert(a surveillance.Alert) gen.SurveillanceAlert {
	out := gen.SurveillanceAlert{
		Id: a.ID.String(), IsLocal: a.Hospital.IsSelf, Syndrome: gen.Syndrome(a.Syndrome),
		Status: gen.SurveillanceAlertStatus(a.Status), Severity: gen.SurveillanceAlertSeverity(a.Severity), Method: a.Method,
		Observed: a.Observed, Expected: float32(a.Expected), Score: float32(a.Score), PeakObserved: a.PeakObserved,
		PeakScore: float32(a.PeakScore), WindowEnd: a.WindowEnd, DetectedAt: a.DetectedAt, EvaluatedAt: a.EvaluatedAt,
		AcknowledgedAt: a.AcknowledgedAt, ClosedAt: a.ClosedAt, SharedAt: a.BroadcastAt, Version: a.Version,
	}
	out.Hospital.Id, out.Hospital.Node, out.Hospital.Name = a.Hospital.ID.String(), a.Hospital.Node, a.Hospital.Name
	return out
}

func f32(v *float64) *float32 {
	if v == nil {
		return nil
	}
	f := float32(*v)
	return &f
}
