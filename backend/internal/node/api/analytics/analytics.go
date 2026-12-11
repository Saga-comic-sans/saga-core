// Package analytics serves the department analytics and its CSV report.
package analytics

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain/analytics"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Analytics implements the analytics part of gen.StrictServerInterface.
type Analytics struct {
	svc   *analytics.Service
	hosps *platform.Service // names the hospitals of the CSV
}

// New returns the analytics handlers.
func New(svc *analytics.Service, hosps *platform.Service) *Analytics {
	return &Analytics{svc: svc, hosps: hosps}
}

// GetAnalytics implements gen.StrictServerInterface.
func (h *Analytics) GetAnalytics(ctx context.Context, req gen.GetAnalyticsRequestObject) (gen.GetAnalyticsResponseObject, error) {
	period := ""
	if req.Params.Period != nil {
		period = string(*req.Params.Period)
	}
	r, err := h.svc.Report(ctx, req.Dept, period)
	if err != nil {
		return nil, err
	}
	a, err := toAnalytics(r)
	return gen.GetAnalytics200JSONResponse(a), err
}

// ExportAnalytics implements gen.StrictServerInterface.
func (h *Analytics) ExportAnalytics(ctx context.Context, req gen.ExportAnalyticsRequestObject) (gen.ExportAnalyticsResponseObject, error) {
	period := ""
	if req.Params.Period != nil {
		period = string(*req.Params.Period)
	}
	r, err := h.svc.Report(ctx, req.Dept, period)
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	if len(r.ByHospital) > 0 {
		list, err := h.hosps.ListHospitals(ctx)
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			names[x.ID] = x.Name
		}
	}
	var buf bytes.Buffer
	if err := analytics.WriteCSV(&buf, r, names); err != nil {
		return nil, err
	}
	return gen.ExportAnalytics200TextcsvResponse{
		Body: &buf, ContentLength: int64(buf.Len()),
		Headers: gen.ExportAnalytics200ResponseHeaders{ContentDisposition: `attachment; filename=` + analytics.Filename(req.Dept, period)},
	}, nil
}

// dto has the JSON shape of gen.Analytics, whose nested types are anonymous.
type dto struct {
	KPIs struct {
		Admissions       int     `json:"admissions"`
		AdmissionsDelta  float64 `json:"admissionsDelta"`
		Occupancy        int     `json:"occupancy"`
		OccupancyDelta   float64 `json:"occupancyDelta"`
		AvgStay          float64 `json:"avgStay"`
		AvgStayDelta     float64 `json:"avgStayDelta"`
		Requests         int     `json:"requests"`
		RequestsIncoming int     `json:"requestsIncoming"`
	} `json:"kpis"`
	Monthly    []monthly    `json:"monthly"`
	Wards      []ward       `json:"wards"`
	Flow       []stageCount `json:"flow"`
	Stay       []bin        `json:"stay"`
	Diagnoses  []diagnosis  `json:"diagnoses"`
	Funnel     []stageCount `json:"funnel"`
	ByHospital []hospital   `json:"byHospital"`
}

type (
	monthly struct {
		Month    string `json:"month"`
		ThisYear int    `json:"thisYear"`
		LastYear int    `json:"lastYear"`
	}
	ward struct {
		Ward  string `json:"ward"`
		Used  int    `json:"used"`
		Total int    `json:"total"`
	}
	stageCount struct {
		Stage string `json:"stage"`
		Count int    `json:"count"`
	}
	bin struct {
		Bin   string `json:"bin"`
		Count int    `json:"count"`
	}
	diagnosis struct {
		Code  string `json:"code"`
		Label string `json:"label"`
		Count int    `json:"count"`
	}
	hospital struct {
		HospitalID string `json:"hospitalId"`
		Sent       int    `json:"sent"`
		Received   int    `json:"received"`
	}
)

func toAnalytics(r analytics.Report) (gen.Analytics, error) {
	d := dto{Monthly: []monthly{}, Wards: []ward{}, Flow: []stageCount{}, Stay: []bin{}, Diagnoses: []diagnosis{}, Funnel: []stageCount{}, ByHospital: []hospital{}}
	d.KPIs.Admissions, d.KPIs.AdmissionsDelta = r.KPIs.Admissions, r.KPIs.AdmissionsDelta
	d.KPIs.Occupancy, d.KPIs.OccupancyDelta = r.KPIs.Occupancy, r.KPIs.OccupancyDelta
	d.KPIs.AvgStay, d.KPIs.AvgStayDelta = r.KPIs.AvgStay, r.KPIs.AvgStayDelta
	d.KPIs.Requests, d.KPIs.RequestsIncoming = r.KPIs.Requests, r.KPIs.RequestsIncoming
	for _, x := range r.Monthly {
		d.Monthly = append(d.Monthly, monthly{x.Month, x.ThisYear, x.LastYear})
	}
	for _, x := range r.Wards {
		d.Wards = append(d.Wards, ward{x.Ward, x.Used, x.Total})
	}
	for _, x := range r.Flow {
		d.Flow = append(d.Flow, stageCount{x.Stage, x.Count})
	}
	for _, x := range r.Stay {
		d.Stay = append(d.Stay, bin{x.Bin, x.Count})
	}
	for _, x := range r.Diagnoses {
		d.Diagnoses = append(d.Diagnoses, diagnosis{x.Code, x.Label, x.Count})
	}
	for _, x := range r.Funnel {
		d.Funnel = append(d.Funnel, stageCount{x.Stage, x.Count})
	}
	for _, x := range r.ByHospital {
		d.ByHospital = append(d.ByHospital, hospital{x.HospitalID.String(), x.Sent, x.Received})
	}
	b, err := json.Marshal(d)
	if err != nil {
		return gen.Analytics{}, err
	}
	var a gen.Analytics
	return a, json.Unmarshal(b, &a)
}
