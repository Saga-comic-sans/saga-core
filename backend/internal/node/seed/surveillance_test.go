package seed

import (
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain/surveillance"
)

// series counts what the detector would read at e.now: the mock patients plus
// the admission history of self, per syndrome, oldest window first.
func (e *Env) series(self string) map[surveillance.Syndrome][]int {
	out := map[surveillance.Syndrome][]int{}
	for _, s := range surveillance.Syndromes {
		out[s] = make([]int, surveillance.SeriesLength)
	}
	add := func(code string, at time.Time) {
		syn, ok := surveillance.Classify(code)
		if w, in := e.window(at); ok && in {
			out[syn][surveillance.SeriesLength-1-w]++
		}
	}
	for _, p := range mockPatients() {
		add(p.dx[0], e.daysAgo(p.admittedDays, p.admittedHour))
	}
	for _, p := range e.admissionHistory(self) {
		add(p.dx[0], p.admitted)
	}
	return out
}

// TestAdmissionHistoryDemo pins the demo story whatever the hour the seed
// runs: CHU Oran has a high respiratory alert, CHU Constantine a respiratory
// alert, CHU Alger nothing, and no other syndrome alerts anywhere.
func TestAdmissionHistoryDemo(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 11, 0, 30, 0, 0, time.UTC)
	for h := 0; h < 24; h++ {
		e := &Env{now: start.Add(time.Duration(h) * time.Hour)}
		for _, self := range []string{"alger", "oran", "constantine"} {
			for syn, counts := range e.series(self) {
				ev := surveillance.Evaluate(counts)
				wantAlert := syn == surveillance.Respiratory && self != "alger"
				if (ev.Level == surveillance.LevelAlert) != wantAlert {
					t.Errorf("%s at %s, %s: %+v, counts %v", self, e.now.Format("15:04"), syn, ev, counts)
				}
				if wantAlert && self == "oran" && ev.Score < 5 {
					t.Errorf("oran at %s: score %.2f, want a high alert (>= 5)", e.now.Format("15:04"), ev.Score)
				}
			}
		}
	}
}

func TestAdmissionHistoryShape(t *testing.T) {
	t.Parallel()
	e := &Env{now: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)}
	mrns := map[string]bool{}
	for _, self := range []string{"alger", "oran", "constantine"} {
		ps := e.admissionHistory(self)
		if len(ps) < 100 || len(ps) > 400 {
			t.Errorf("%s: %d history patients, want a few hundred", self, len(ps))
		}
		for _, p := range ps {
			if p.admitted.After(e.now) || !p.admitted.After(e.now.Add(-surveillance.SeriesLength*24*time.Hour)) {
				t.Fatalf("%s: admitted %s outside the history", self, p.admitted)
			}
			if _, ok := surveillance.Classify(p.dx[0]); !ok {
				t.Fatalf("%s: %s is not a watched syndrome", self, p.dx[0])
			}
			if len(doctors[p.dept]) == 0 || (p.status != "discharged" && p.status != "outpatient" && p.bed == "") {
				t.Fatalf("%s: incomplete patient %+v", self, p)
			}
		}
		if self == "alger" {
			for _, p := range ps {
				mrns[p.mrn] = true
			}
			if len(mrns) != len(ps) {
				t.Fatalf("duplicate MRNs in %s", self)
			}
		}
	}
	for _, p := range mockPatients() {
		if mrns[p.mrn] {
			t.Fatalf("history MRN %s clashes with a mock patient", p.mrn)
		}
	}
}
