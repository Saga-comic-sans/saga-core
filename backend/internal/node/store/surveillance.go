package store

import (
	"context"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/surveillance"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func toAlert(a sqlc.SurveillanceAlert, h surveillance.Hospital) surveillance.Alert {
	return surveillance.Alert{
		ID: a.ID, Hospital: h, Syndrome: surveillance.Syndrome(a.Syndrome), Status: a.Status, Severity: a.Severity,
		Method: a.Method, Observed: int(a.Observed), Expected: float64(a.Expected), Score: float64(a.Score),
		PeakObserved: int(a.PeakObserved), PeakScore: float64(a.PeakScore), WindowEnd: a.WindowEnd,
		DetectedAt: a.DetectedAt, EvaluatedAt: a.EvaluatedAt, AcknowledgedBy: fromPgUUID(a.AcknowledgedBy),
		AcknowledgedAt: fromPgTime(a.AcknowledgedAt), ClosedAt: fromPgTime(a.ClosedAt), BroadcastAt: fromPgTime(a.BroadcastAt),
		Version: int(a.Version),
	}
}

// LockScan implements surveillance.Repo.
func (s *Store) LockScan(ctx context.Context, tx domain.Tx) error {
	return mapErr(s.Q(tx).LockSurveillanceScan(ctx))
}

// SelfHospital implements surveillance.Repo.
func (s *Store) SelfHospital(ctx context.Context, tx domain.Tx) (surveillance.Hospital, error) {
	p, err := s.Q(tx).GetSelfPeer(ctx)
	return surveillance.Hospital{ID: p.ID, Node: p.NodeID, Name: p.Name, IsSelf: true}, mapErr(err)
}

// CountAdmissions implements surveillance.Repo.
func (s *Store) CountAdmissions(ctx context.Context, tx domain.Tx, home uuid.UUID, since, until time.Time) ([]surveillance.WindowCount, error) {
	rows, err := s.Q(tx).CountAdmissionsByWindow(ctx, sqlc.CountAdmissionsByWindowParams{Until: until, HomePeerID: home, Since: since})
	out := make([]surveillance.WindowCount, len(rows))
	for i, r := range rows {
		out[i] = surveillance.WindowCount{Window: int(r.WindowIndex), Code: r.DiagnosisCode, Admissions: int(r.Admissions)}
	}
	return out, mapErr(err)
}

// LiveAlertsOf implements surveillance.Repo. The hospital carries only its id.
func (s *Store) LiveAlertsOf(ctx context.Context, tx domain.Tx, home uuid.UUID) ([]surveillance.Alert, error) {
	rows, err := s.Q(tx).ListLiveAlertsOf(ctx, home)
	out := make([]surveillance.Alert, len(rows))
	for i, a := range rows {
		out[i] = toAlert(a, surveillance.Hospital{ID: home})
	}
	return out, mapErr(err)
}

// RecentlyDismissed implements surveillance.Repo.
func (s *Store) RecentlyDismissed(ctx context.Context, tx domain.Tx, home uuid.UUID, syn surveillance.Syndrome, since time.Time) (bool, error) {
	ok, err := s.Q(tx).RecentlyDismissed(ctx, sqlc.RecentlyDismissedParams{HomePeerID: home, Syndrome: string(syn), Since: since})
	return ok, mapErr(err)
}

// InsertAlert implements surveillance.Repo.
func (s *Store) InsertAlert(ctx context.Context, tx domain.Tx, a surveillance.Alert) error {
	return mapErr(s.Q(tx).InsertSurveillanceAlert(ctx, sqlc.InsertSurveillanceAlertParams{
		ID: a.ID, HomePeerID: a.Hospital.ID, Syndrome: string(a.Syndrome), Status: a.Status, Severity: a.Severity,
		Method: a.Method, Observed: int32(a.Observed), Expected: float32(a.Expected), Score: float32(a.Score),
		PeakObserved: int32(a.PeakObserved), PeakScore: float32(a.PeakScore), WindowEnd: a.WindowEnd,
		DetectedAt: a.DetectedAt, EvaluatedAt: a.EvaluatedAt, CreatedAt: a.DetectedAt, UpdatedAt: a.DetectedAt,
	}))
}

// UpdateAlert implements surveillance.Repo.
func (s *Store) UpdateAlert(ctx context.Context, tx domain.Tx, a surveillance.Alert, now time.Time) error {
	n, err := s.Q(tx).UpdateSurveillanceAlert(ctx, sqlc.UpdateSurveillanceAlertParams{
		ID: a.ID, Version: int32(a.Version), Status: a.Status, Severity: a.Severity, Observed: int32(a.Observed),
		Expected: float32(a.Expected), Score: float32(a.Score), PeakObserved: int32(a.PeakObserved),
		PeakScore: float32(a.PeakScore), WindowEnd: a.WindowEnd, EvaluatedAt: a.EvaluatedAt,
		AcknowledgedBy: pgUUID(a.AcknowledgedBy), AcknowledgedAt: pgTime(a.AcknowledgedAt), ClosedAt: pgTime(a.ClosedAt),
		UpdatedAt: now,
	})
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return fmt.Errorf("%w: surveillance alert %s changed since version %d", domain.ErrConflict, a.ID, a.Version)
	}
	return nil
}

// Alert implements surveillance.Repo.
func (s *Store) Alert(ctx context.Context, tx domain.Tx, id uuid.UUID) (surveillance.Alert, error) {
	r, err := s.Q(tx).GetSurveillanceAlert(ctx, id)
	if err != nil {
		return surveillance.Alert{}, mapErr(err)
	}
	h := surveillance.Hospital{ID: r.SurveillanceAlert.HomePeerID, Node: r.NodeID, Name: r.HospitalName, IsSelf: r.IsSelf}
	return toAlert(r.SurveillanceAlert, h), nil
}

// ListAlerts implements surveillance.Repo.
func (s *Store) ListAlerts(ctx context.Context, tx domain.Tx, liveOnly bool, limit int) ([]surveillance.Alert, error) {
	rows, err := s.Q(tx).ListSurveillanceAlerts(ctx, sqlc.ListSurveillanceAlertsParams{LiveOnly: liveOnly, MaxRows: int32(limit)})
	out := make([]surveillance.Alert, len(rows))
	for i, r := range rows {
		h := surveillance.Hospital{ID: r.SurveillanceAlert.HomePeerID, Node: r.NodeID, Name: r.HospitalName, IsSelf: r.IsSelf}
		out[i] = toAlert(r.SurveillanceAlert, h)
	}
	return out, mapErr(err)
}
