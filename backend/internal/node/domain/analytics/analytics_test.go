package analytics_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/analytics"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type fake struct {
	analytics.Repo
	admissions []int // current, previous
	calls      int
	received   int
}

func (f *fake) DepartmentExists(_ context.Context, _ domain.Tx, d string) error {
	if d != "cardiology" {
		return domain.ErrNotFound
	}
	return nil
}
func (f *fake) Monthly(context.Context, domain.Tx, string, analytics.Window) (map[[2]int]int, error) {
	return map[[2]int]int{{2026, 12}: 7, {2025, 12}: 5}, nil
}
func (f *fake) Admissions(context.Context, domain.Tx, string, analytics.Window, time.Time) (int, float64, error) {
	f.calls++
	return f.admissions[(f.calls-1)%2], 4.0 + float64(f.calls), nil
}
func (f *fake) Stay(context.Context, domain.Tx, string, analytics.Window, time.Time) (map[string]int, error) {
	return map[string]int{"3": 2}, nil
}
func (f *fake) Diagnoses(context.Context, domain.Tx, string, analytics.Window) ([]analytics.Diagnosis, error) {
	return nil, nil
}
func (f *fake) Flow(context.Context, domain.Tx, string, time.Time) (map[string]int, error) {
	return map[string]int{"admitted": 3}, nil
}
func (f *fake) Wards(context.Context, domain.Tx, string) ([]analytics.Ward, error) {
	return []analytics.Ward{{Ward: "A", Used: 3, Total: 4}, {Ward: "B", Used: 0, Total: 4}}, nil
}
func (f *fake) Requests(context.Context, domain.Tx, analytics.Window) (int, int, error) {
	return 0, 0, nil
}
func (f *fake) Funnel(context.Context, domain.Tx, analytics.Window) (int, int, int, int, error) {
	return f.received, 0, 0, 0, nil
}
func (f *fake) ByHospital(context.Context, domain.Tx, analytics.Window) ([]analytics.Hospital, error) {
	return nil, nil
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

func TestReport(t *testing.T) {
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New()})
	s := analytics.NewService(&fake{admissions: []int{12, 10}}, clock{})
	r, err := s.Report(ctx, "cardiology", "")
	if err != nil {
		t.Fatal(err)
	}
	k := r.KPIs
	if k.Admissions != 12 || k.AdmissionsDelta != 20 || k.Occupancy != 38 || k.AvgStay != 5 || k.AvgStayDelta != -1 {
		t.Fatalf("kpis = %+v", k)
	}
	if len(r.Monthly) != 12 || r.Monthly[11].ThisYear != 7 || r.Monthly[11].LastYear != 5 || len(r.Stay) != 10 || r.Stay[2].Count != 2 || len(r.Flow) != 5 {
		t.Fatalf("report = %+v", r)
	}
	if r.Funnel == nil || len(r.Funnel) != 0 || r.ByHospital == nil || len(r.ByHospital) != 0 || r.Diagnoses == nil {
		t.Fatalf("empty widgets must be empty slices: %+v", r)
	}
}

func TestReportErrors(t *testing.T) {
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New()})
	s := analytics.NewService(&fake{admissions: []int{0, 0}}, clock{})
	if _, err := s.Report(ctx, "cardiology", "decade"); err == nil || !strings.Contains(err.Error(), "validation") {
		t.Fatalf("period error = %v", err)
	}
	if _, err := s.Report(ctx, "nowhere", "week"); err != domain.ErrNotFound {
		t.Fatalf("dept error = %v", err)
	}
	if _, err := s.Report(context.Background(), "cardiology", "week"); err != domain.ErrUnauthenticated {
		t.Fatalf("auth error = %v", err)
	}
	// no previous admissions: no delta, no division by zero
	r, err := s.Report(ctx, "cardiology", "week")
	if err != nil || r.KPIs.AdmissionsDelta != 0 {
		t.Fatalf("%+v %v", r.KPIs, err)
	}
}

func TestCSVDefusesFormulas(t *testing.T) {
	var buf bytes.Buffer
	r := analytics.Report{Diagnoses: []analytics.Diagnosis{{Code: "X", Label: "=HYPERLINK(1)", Count: 1}}}
	if err := analytics.WriteCSV(&buf, r, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "X,'=HYPERLINK(1),1") {
		t.Fatalf("csv:\n%s", buf.String())
	}
}
