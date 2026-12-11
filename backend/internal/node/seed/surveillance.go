package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain/surveillance"
)

// The admission history gives the outbreak detector a baseline: three weeks of
// synthetic admissions for the watched syndromes, different at each hospital,
// on top of the mock patients. CHU Oran gets a strong influenza-like outbreak
// over the last 4 days, CHU Constantine a smaller one, CHU Alger none, so the
// demo shows a high alert, a moderate alert and a quiet hospital.

// historyBaseline is the mean number of admissions per 24 h for each syndrome.
var historyBaseline = map[surveillance.Syndrome]float64{
	surveillance.Respiratory:      5,
	surveillance.Gastrointestinal: 2,
	surveillance.FeverSepsis:      1,
	surveillance.Rash:             0.2,
	surveillance.Neurological:     0.1,
}

// historyOutbreaks adds admissions per window (index 0 = the last 24 h) at
// one hospital, on top of the baseline.
var historyOutbreaks = map[string]map[surveillance.Syndrome][]int{
	"oran":        {surveillance.Respiratory: {22, 14, 8, 4}},
	"constantine": {surveillance.Respiratory: {10, 6, 3}},
}

// historyWilayas are the wilayas each hospital's patients come from.
var historyWilayas = map[string][]string{
	"alger":       wilayas,
	"oran":        {"Oran", "Aïn Témouchent", "Mostaganem", "Mascara", "Sidi Bel Abbès", "Relizane"},
	"constantine": {"Constantine", "Mila", "Skikda", "Oum El Bouaghi", "Guelma", "Batna"},
}

type historyCase struct {
	dept string
	dx   [3]string
}

// historyCases are the departments and diagnoses of each syndrome: a child
// case first, then adult cases. The outbreak cases are the first adult case.
var historyCases = map[surveillance.Syndrome]struct {
	childShare float64
	child      []historyCase
	adult      []historyCase
}{
	surveillance.Respiratory: {0.35,
		[]historyCase{{"pediatrics", [3]string{"J21.9", "Bronchiolitis", "bronchiolitis"}}, {"pediatrics", [3]string{"J06.9", "Upper respiratory infection", "fever and cough"}}},
		[]historyCase{{"emergency", [3]string{"J11.1", "Influenza", "fever and cough"}}, {"emergency", [3]string{"J18.9", "Pneumonia", "fever and cough"}}, {"emergency", [3]string{"J06.9", "Upper respiratory infection", "sore throat and fever"}}}},
	surveillance.Gastrointestinal: {0.5,
		[]historyCase{{"pediatrics", [3]string{"A09", "Gastroenteritis", "dehydration"}}},
		[]historyCase{{"emergency", [3]string{"A08.4", "Viral intestinal infection", "diarrhoea and vomiting"}}, {"emergency", [3]string{"A09", "Gastroenteritis", "dehydration"}}}},
	surveillance.FeverSepsis: {0.1,
		[]historyCase{{"pediatrics", [3]string{"R50.9", "Fever", "fever"}}},
		[]historyCase{{"icu", [3]string{"A41.9", "Sepsis", "sepsis"}}, {"emergency", [3]string{"R50.9", "Fever", "fever"}}}},
	surveillance.Rash: {0.8,
		[]historyCase{{"pediatrics", [3]string{"B05.9", "Measles", "fever and rash"}}, {"pediatrics", [3]string{"B01.9", "Varicella", "rash"}}},
		[]historyCase{{"emergency", [3]string{"B01.9", "Varicella", "rash"}}}},
	surveillance.Neurological: {0.3,
		[]historyCase{{"pediatrics", [3]string{"G03.9", "Meningitis", "fever and neck stiffness"}}},
		[]historyCase{{"emergency", [3]string{"G03.9", "Meningitis", "fever and neck stiffness"}}}},
}

type historyPatient struct {
	mrn, first, last, sex, dept  string
	age                          int
	status, ward, bed, attending string
	dx                           [3]string
	blood, cnas, phone, wilaya   string
	admitted                     time.Time
	dobMonth, dobDay             int
}

// admissionHistory generates the history of hospital self (a mock hospital id)
// at e.now. The baseline draw tops up what the mock patients already count in
// each window, so the total follows the baseline whatever the time of day.
// Counts and patient details use separate streams, so changing one never
// shifts the other.
func (e *Env) admissionHistory(self string) []historyPatient {
	h := fnv.New32a()
	h.Write([]byte(self))
	counts, r := newRng(20261211^h.Sum32()), newRng(20261212^h.Sum32())

	mock := map[surveillance.Syndrome][]int{}
	for _, s := range surveillance.Syndromes {
		mock[s] = make([]int, surveillance.SeriesLength)
	}
	for _, p := range mockPatients() {
		syn, ok := surveillance.Classify(p.dx[0])
		if w, in := e.window(e.daysAgo(p.admittedDays, p.admittedHour)); ok && in {
			mock[syn][w]++
		}
	}

	var out []historyPatient
	seq := 1000
	for w := surveillance.SeriesLength - 1; w >= 0; w-- {
		for _, syn := range surveillance.Syndromes {
			extra := 0
			if o := historyOutbreaks[self][syn]; w < len(o) {
				extra = o[w]
			}
			base := max(baselineDraw(counts, historyBaseline[syn])-mock[syn][w], 0)
			for i := 0; i < base+extra; i++ {
				out = append(out, e.historyPatient(r, self, syn, w, i >= base, &seq))
			}
		}
	}
	return out
}

// window returns the 24 h window of t (0 = the last 24 h) and whether it is
// inside the history.
func (e *Env) window(t time.Time) (int, bool) {
	if t.After(e.now) {
		return 0, false
	}
	w := int(e.now.Sub(t) / (surveillance.WindowHours * time.Hour))
	return w, w < surveillance.SeriesLength
}

func (e *Env) historyPatient(r *rng, self string, syn surveillance.Syndrome, w int, outbreak bool, seq *int) historyPatient {
	cases := historyCases[syn]
	var p historyPatient
	var c historyCase
	switch {
	case outbreak:
		c = cases.adult[0]
		p.age = r.int(18, 85)
	case r.chance(cases.childShare):
		c = pick(r, cases.child)
		p.age = r.int(0, 14)
	default:
		c = pick(r, cases.adult)
		p.age = r.int(18, 90)
	}
	p.dept, p.dx = c.dept, c.dx
	if r.chance(0.5) {
		p.sex, p.first = "F", pick(r, firstF)
	} else {
		p.sex, p.first = "M", pick(r, firstM)
	}
	p.last = pick(r, lastNames)
	p.dobMonth, p.dobDay = r.int(0, 11), r.int(1, 28)
	// A random minute inside window w: in (now - (w+1)*24h, now - w*24h].
	span := float64(surveillance.WindowHours * time.Hour)
	p.admitted = e.now.Add(-time.Duration((float64(w) + r.next()) * span)).Truncate(time.Minute)
	if p.admitted.Before(e.now.Add(-time.Duration(float64(w+1) * span))) {
		p.admitted = p.admitted.Add(time.Minute)
	}
	switch {
	case w <= 2:
		p.status = weighted(r, []weight[string]{{"admitted", 5}, {"observation", 3}, {"outpatient", 2}})
	case w <= 6:
		p.status = weighted(r, []weight[string]{{"admitted", 2}, {"discharged", 5}})
	default:
		p.status = "discharged"
	}
	switch p.status {
	case "outpatient":
		p.ward = "Outpatient"
	case "discharged":
		p.ward = "Discharged"
	default:
		p.ward = pick(r, wards[p.dept])
		p.bed = pad2(r.int(1, 24))
	}
	p.attending = pick(r, doctors[p.dept])
	p.blood = weighted(r, bloodW)
	p.cnas = fmt.Sprintf("%d %d %d %s", r.int(10, 21), r.int(1000, 9999), r.int(1000, 9999), pad2(r.int(0, 99)))
	p.phone = fmt.Sprintf("+213 %s%d %d %d %d", pick(r, []string{"5", "6", "7"}), r.int(10, 99), r.int(10, 99), r.int(10, 99), r.int(10, 99))
	p.wilaya = pick(r, historyWilayas[self])
	p.mrn = fmt.Sprintf("0050-%d", *seq)
	*seq++
	return p
}

// baselineDraw is a day's count around mean: within 40 % of it for common
// syndromes, one case with probability mean for rare ones. It is quieter than
// a Poisson draw on purpose, so the demo baseline never raises an alert by chance.
func baselineDraw(r *rng, mean float64) int {
	if mean < 1 {
		if r.chance(mean) {
			return 1
		}
		return 0
	}
	return int(math.Round(mean * (0.6 + 0.8*r.next())))
}

// SeedAdmissionHistory inserts the admission history of this hospital (self is
// its mock id). It runs after SeedPatients.
func SeedAdmissionHistory(ctx context.Context, q *sqlc.Queries, env *Env, self string) error {
	for _, p := range env.admissionHistory(self) {
		custom, err := json.Marshal(map[string]any{"cnas": p.cnas})
		if err != nil {
			return err
		}
		var bed *string
		if p.bed != "" {
			bed = &p.bed
		}
		err = q.InsertPatient(ctx, sqlc.InsertPatientParams{
			ID: env.IDs.New(), HomePeerID: env.id(self), Mrn: p.mrn, FirstName: p.first, LastName: p.last, Sex: p.sex,
			Dob:       time.Date(env.now.Year()-p.age, time.Month(p.dobMonth+1), p.dobDay, 0, 0, 0, 0, time.UTC),
			BloodType: p.blood, Phone: p.phone, Wilaya: p.wilaya, Allergies: []string{}, DepartmentID: p.dept,
			Ward: p.ward, Bed: bed, AttendingID: pgtype.UUID{Bytes: env.id(p.attending), Valid: true}, Status: p.status,
			AdmittedAt: p.admitted, Reason: p.dx[2], DiagnosisCode: p.dx[0], DiagnosisLabel: p.dx[1],
			Custom: custom, CreatedAt: p.admitted, UpdatedAt: p.admitted,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
