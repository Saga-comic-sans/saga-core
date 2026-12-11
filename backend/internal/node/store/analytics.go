package store

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/analytics"
)

// AnalyticsRepo implements analytics.Repo.
func (s *Store) AnalyticsRepo() analytics.Repo { return analyticsRepo{s} }

type analyticsRepo struct{ *Store }

func (r analyticsRepo) DepartmentExists(ctx context.Context, tx domain.Tx, dept string) error {
	_, err := r.Q(tx).GetDepartment(ctx, dept)
	return mapErr(err)
}

func (r analyticsRepo) Monthly(ctx context.Context, tx domain.Tx, dept string, w analytics.Window) (map[[2]int]int, error) {
	rows, err := r.Q(tx).AnalyticsMonthly(ctx, sqlc.AnalyticsMonthlyParams{Dept: dept, FromAt: w.From, ToAt: w.To})
	out := map[[2]int]int{}
	for _, x := range rows {
		out[[2]int{int(x.Yr), int(x.Mon)}] = int(x.N)
	}
	return out, mapErr(err)
}

func (r analyticsRepo) Admissions(ctx context.Context, tx domain.Tx, dept string, w analytics.Window, now time.Time) (int, float64, error) {
	x, err := r.Q(tx).AnalyticsWindow(ctx, sqlc.AnalyticsWindowParams{Now: now, Dept: dept, FromAt: w.From, ToAt: w.To})
	return int(x.Admissions), x.AvgStayDays, mapErr(err)
}

func (r analyticsRepo) Stay(ctx context.Context, tx domain.Tx, dept string, w analytics.Window, now time.Time) (map[string]int, error) {
	rows, err := r.Q(tx).AnalyticsStay(ctx, sqlc.AnalyticsStayParams{Now: now, Dept: dept, FromAt: w.From, ToAt: w.To})
	out := map[string]int{}
	for _, x := range rows {
		out[x.Bin] = int(x.N)
	}
	return out, mapErr(err)
}

func (r analyticsRepo) Diagnoses(ctx context.Context, tx domain.Tx, dept string, w analytics.Window) ([]analytics.Diagnosis, error) {
	rows, err := r.Q(tx).AnalyticsDiagnoses(ctx, sqlc.AnalyticsDiagnosesParams{Dept: dept, FromAt: w.From, ToAt: w.To})
	out := make([]analytics.Diagnosis, len(rows))
	for i, x := range rows {
		out[i] = analytics.Diagnosis{Code: x.Code, Label: x.Label, Count: int(x.N)}
	}
	return out, mapErr(err)
}

func (r analyticsRepo) Flow(ctx context.Context, tx domain.Tx, dept string, dayStart time.Time) (map[string]int, error) {
	rows, err := r.Q(tx).AnalyticsFlow(ctx, sqlc.AnalyticsFlowParams{Dept: dept, DayStart: dayStart})
	out := map[string]int{}
	for _, x := range rows {
		out[x.Status] = int(x.N)
	}
	return out, mapErr(err)
}

func (r analyticsRepo) Wards(ctx context.Context, tx domain.Tx, dept string) ([]analytics.Ward, error) {
	rows, err := r.Q(tx).AnalyticsWards(ctx, dept)
	out := make([]analytics.Ward, len(rows))
	for i, x := range rows {
		out[i] = analytics.Ward{Ward: x.Ward, Used: int(x.Used), Total: int(x.Total)}
	}
	return out, mapErr(err)
}

func (r analyticsRepo) Requests(ctx context.Context, tx domain.Tx, w analytics.Window) (int, int, error) {
	x, err := r.Q(tx).AnalyticsRequests(ctx, sqlc.AnalyticsRequestsParams{FromAt: w.From, ToAt: w.To})
	return int(x.Sent), int(x.Incoming), mapErr(err)
}

func (r analyticsRepo) Funnel(ctx context.Context, tx domain.Tx, w analytics.Window) (int, int, int, int, error) {
	x, err := r.Q(tx).AnalyticsFunnel(ctx, sqlc.AnalyticsFunnelParams{FromAt: w.From, ToAt: w.To})
	return int(x.Received), int(x.Accepted), int(x.Fulfilled), int(x.WithinSla), mapErr(err)
}

func (r analyticsRepo) ByHospital(ctx context.Context, tx domain.Tx, w analytics.Window) ([]analytics.Hospital, error) {
	rows, err := r.Q(tx).AnalyticsByHospital(ctx, sqlc.AnalyticsByHospitalParams{FromAt: w.From, ToAt: w.To})
	out := make([]analytics.Hospital, len(rows))
	for i, x := range rows {
		out[i] = analytics.Hospital{HospitalID: x.HospitalID, Sent: int(x.Sent), Received: int(x.Received)}
	}
	return out, mapErr(err)
}
