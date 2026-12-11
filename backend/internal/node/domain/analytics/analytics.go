// Package analytics computes the department analytics page: admissions,
// occupancy, stays, flow, diagnoses and the inter-hospital request funnel.
package analytics

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Periods the page offers; each is the length of the window the KPIs, stay
// histogram and diagnoses cover, ending now, compared with the window before it.
const (
	Week  = "week"
	Month = "month"
	Year  = "year"
)

var windowDays = map[string]int{Week: 7, Month: 30, Year: 365}

// ValidPeriod reports whether p is a period; an empty one is Month.
func ValidPeriod(p string) bool { _, ok := windowDays[p]; return ok || p == "" }

// Report is the analytics of one department and period.
type Report struct {
	KPIs       KPIs
	Monthly    []Monthly
	Wards      []Ward
	Flow       []Flow
	Stay       []Bin
	Diagnoses  []Diagnosis
	Funnel     []Count
	ByHospital []Hospital
}

// KPIs are the four stat cards.
type KPIs struct {
	Admissions       int
	AdmissionsDelta  float64 // percent against the previous window
	Occupancy        int     // percent of beds in use
	OccupancyDelta   float64
	AvgStay          float64 // days
	AvgStayDelta     float64
	Requests         int // inter-hospital requests sent or received
	RequestsIncoming int
}

// Monthly is admissions of one calendar month, this year and last.
type (
	Monthly struct {
		Month              string
		ThisYear, LastYear int
	}
	Ward struct {
		Ward        string
		Used, Total int
	}
	Flow struct {
		Stage string
		Count int
	}
	Bin struct {
		Bin   string
		Count int
	}
	Diagnosis struct {
		Code, Label string
		Count       int
	}
	Count struct {
		Stage string
		Count int
	}
	Hospital struct {
		HospitalID     uuid.UUID
		Sent, Received int
	}
)

// Window is a half-open time range.
type Window struct{ From, To time.Time }

// Repo is what the analytics module needs from storage.
type Repo interface {
	DepartmentExists(ctx context.Context, tx domain.Tx, dept string) error                    // domain.ErrNotFound when unknown
	Monthly(ctx context.Context, tx domain.Tx, dept string, w Window) (map[[2]int]int, error) // (year, month) -> admissions
	Admissions(ctx context.Context, tx domain.Tx, dept string, w Window, now time.Time) (count int, avgStayDays float64, err error)
	Stay(ctx context.Context, tx domain.Tx, dept string, w Window, now time.Time) (map[string]int, error)
	Diagnoses(ctx context.Context, tx domain.Tx, dept string, w Window) ([]Diagnosis, error)
	Flow(ctx context.Context, tx domain.Tx, dept string, dayStart time.Time) (map[string]int, error) // patient status -> count
	Wards(ctx context.Context, tx domain.Tx, dept string) ([]Ward, error)
	Requests(ctx context.Context, tx domain.Tx, w Window) (sent, incoming int, err error)
	Funnel(ctx context.Context, tx domain.Tx, w Window) (received, accepted, fulfilled, withinSLA int, err error)
	ByHospital(ctx context.Context, tx domain.Tx, w Window) ([]Hospital, error)
}

// Service computes reports on request. ponytail: no cache; if a widget takes more
// than 300 ms on a large node, cache Report per department and period for 60 s here.
type Service struct {
	repo  Repo
	clock domain.Clock
}

// NewService wires the analytics module.
func NewService(repo Repo, clock domain.Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

var months = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

var stayBins = []string{"1", "2", "3", "4", "5", "6", "7", "8–10", "11–14", "15+"}

// flowStages maps the stages of the page to patient statuses.
var flowStages = []struct{ Stage, Status string }{
	{"Waiting", "outpatient"}, {"Triage", "observation"}, {"In treatment", "critical"}, {"Admitted", "admitted"}, {"Discharged", "discharged"},
}

// Report returns the analytics of dept for period (empty = month).
func (s *Service) Report(ctx context.Context, dept, period string) (Report, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return Report{}, err
	}
	if period == "" {
		period = Month
	}
	days, ok := windowDays[period]
	if !ok {
		return Report{}, domain.Invalid("period", "Use week, month or year")
	}
	if err := s.repo.DepartmentExists(ctx, nil, dept); err != nil {
		return Report{}, err
	}
	return s.compute(ctx, dept, days, s.clock.Now())
}

func (s *Service) compute(ctx context.Context, dept string, days int, now time.Time) (Report, error) {
	y0, m0, d0 := now.Date()
	// The window ends at the end of today: the demo admits patients later today than now.
	cur := Window{From: now.AddDate(0, 0, -days), To: time.Date(y0, m0, d0+1, 0, 0, 0, 0, now.Location())}
	prev := Window{From: cur.From.AddDate(0, 0, -days), To: cur.From}
	year := now.Year()
	loc := now.Location()
	yearWin := Window{From: time.Date(year-1, 1, 1, 0, 0, 0, 0, loc), To: time.Date(year+1, 1, 1, 0, 0, 0, 0, loc)}

	var r Report
	byMonth, err := s.repo.Monthly(ctx, nil, dept, yearWin)
	if err != nil {
		return r, err
	}
	r.Monthly = make([]Monthly, 12)
	for i, m := range months {
		r.Monthly[i] = Monthly{Month: m, ThisYear: byMonth[[2]int{year, i + 1}], LastYear: byMonth[[2]int{year - 1, i + 1}]}
	}

	n, avg, err := s.repo.Admissions(ctx, nil, dept, cur, now)
	if err != nil {
		return r, err
	}
	pn, pavg, err := s.repo.Admissions(ctx, nil, dept, prev, now)
	if err != nil {
		return r, err
	}
	r.KPIs.Admissions, r.KPIs.AvgStay = n, round1(avg)
	if pn > 0 {
		r.KPIs.AdmissionsDelta = round1(float64(n-pn) / float64(pn) * 100)
	}
	if pn > 0 {
		r.KPIs.AvgStayDelta = round1(avg - pavg)
	}

	if r.Wards, err = s.repo.Wards(ctx, nil, dept); err != nil {
		return r, err
	}
	if r.Wards == nil {
		r.Wards = []Ward{}
	}
	used, total := 0, 0
	for _, w := range r.Wards {
		used, total = used+w.Used, total+w.Total
	}
	if total > 0 {
		r.KPIs.Occupancy = int(math.Round(float64(used) / float64(total) * 100))
	}
	// ponytail: occupancy has no history table, so its delta is 0; add daily occupancy snapshots to fill it.

	stay, err := s.repo.Stay(ctx, nil, dept, cur, now)
	if err != nil {
		return r, err
	}
	for _, b := range stayBins {
		r.Stay = append(r.Stay, Bin{Bin: b, Count: stay[b]})
	}

	if r.Diagnoses, err = s.repo.Diagnoses(ctx, nil, dept, cur); err != nil {
		return r, err
	}
	if r.Diagnoses == nil {
		r.Diagnoses = []Diagnosis{}
	}

	y, mo, d := now.Date()
	flow, err := s.repo.Flow(ctx, nil, dept, time.Date(y, mo, d, 0, 0, 0, 0, loc))
	if err != nil {
		return r, err
	}
	for _, f := range flowStages {
		r.Flow = append(r.Flow, Flow{Stage: f.Stage, Count: flow[f.Status]})
	}

	sent, incoming, err := s.repo.Requests(ctx, nil, cur)
	if err != nil {
		return r, err
	}
	r.KPIs.Requests, r.KPIs.RequestsIncoming = sent+incoming, incoming

	r.Funnel, r.ByHospital = []Count{}, []Hospital{}
	rec, acc, ful, sla, err := s.repo.Funnel(ctx, nil, cur)
	if err != nil {
		return r, err
	}
	if rec > 0 {
		r.Funnel = []Count{{"Received", rec}, {"Accepted", acc}, {"Fulfilled", ful}, {"Within SLA", sla}}
	}
	hs, err := s.repo.ByHospital(ctx, nil, cur)
	if err != nil {
		return r, err
	}
	if hs != nil {
		r.ByHospital = hs
	}
	return r, nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// WriteCSV writes every widget of r, one section per widget separated by a blank line.
func WriteCSV(w io.Writer, r Report, names map[uuid.UUID]string) error {
	cw := csv.NewWriter(w)
	section := func(title string, header []string, rows [][]string) {
		_ = cw.Write([]string{title})
		_ = cw.Write(header)
		for _, row := range rows {
			for i, c := range row {
				row[i] = defuse(c)
			}
			_ = cw.Write(row)
		}
		_ = cw.Write(nil)
	}
	i, f := strconv.Itoa, func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	k := r.KPIs
	section("Key figures", []string{"Metric", "Value"}, [][]string{
		{"Admissions", i(k.Admissions)}, {"Admissions change (%)", f(k.AdmissionsDelta)}, {"Bed occupancy (%)", i(k.Occupancy)},
		{"Bed occupancy change (pts)", f(k.OccupancyDelta)}, {"Average stay (days)", f(k.AvgStay)}, {"Average stay change (days)", f(k.AvgStayDelta)},
		{"Inter-hospital requests", i(k.Requests)}, {"Incoming requests", i(k.RequestsIncoming)},
	})
	rows := [][]string{}
	for _, m := range r.Monthly {
		rows = append(rows, []string{m.Month, i(m.ThisYear), i(m.LastYear)})
	}
	section("Admissions per month", []string{"Month", "This year", "Last year"}, rows)
	rows = nil
	for _, x := range r.Wards {
		rows = append(rows, []string{x.Ward, i(x.Used), i(x.Total)})
	}
	section("Bed occupancy by ward", []string{"Ward", "In use", "Total"}, rows)
	rows = nil
	for _, x := range r.Flow {
		rows = append(rows, []string{x.Stage, i(x.Count)})
	}
	section("Patient flow today", []string{"Stage", "Patients"}, rows)
	rows = nil
	for _, x := range r.Stay {
		rows = append(rows, []string{x.Bin, i(x.Count)})
	}
	section("Length of stay (days)", []string{"Days", "Stays"}, rows)
	rows = nil
	for _, x := range r.Diagnoses {
		rows = append(rows, []string{x.Code, x.Label, i(x.Count)})
	}
	section("Top diagnoses", []string{"Code", "Diagnosis", "Admissions"}, rows)
	rows = nil
	for _, x := range r.Funnel {
		rows = append(rows, []string{x.Stage, i(x.Count)})
	}
	section("Request funnel", []string{"Stage", "Requests"}, rows)
	rows = nil
	for _, x := range r.ByHospital {
		name := names[x.HospitalID]
		if name == "" {
			name = x.HospitalID.String()
		}
		rows = append(rows, []string{name, i(x.Sent), i(x.Received)})
	}
	section("Requests by hospital", []string{"Hospital", "Sent", "Received"}, rows)
	cw.Flush()
	return cw.Error()
}

// defuse stops a spreadsheet from running a cell as a formula.
func defuse(c string) string {
	if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
		if _, err := strconv.ParseFloat(c, 64); err != nil {
			return "'" + c
		}
	}
	return c
}

// Filename is the download name of the CSV report.
func Filename(dept, period string) string {
	if period == "" {
		period = Month
	}
	return fmt.Sprintf("saga-%s-analytics-%s.csv", dept, period)
}
