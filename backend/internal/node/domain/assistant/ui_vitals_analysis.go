package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// vitalsAnalysis is the data analysis component: one patient's vital signs
// as trend lines (inline SVG drawn here, no chart library), with latest,
// min, max, mean, trend and how many readings were outside the normal range.
type vitalsAnalysis struct{}

func (vitalsAnalysis) Type() string { return "vitals_analysis" }

func (vitalsAnalysis) Description() string {
	return "Trend analysis of one patient's vital signs: a chart per vital with latest, min, max, mean, trend and abnormal readings. Use it for trends, evolution, or 'how is this patient doing'."
}

func (vitalsAnalysis) Parameters() map[string]any {
	return object(map[string]any{
		"patient_id": patientIDParam,
		"days":       map[string]any{"type": "integer", "description": "Look back this many days, 1-90 (default 14)"},
	})
}

// Chart geometry (SVG user units).
const (
	chartW, chartH, chartPad = 300.0, 72.0, 6.0
)

// series is one vital sign (blood pressure has two lines).
type series struct {
	Label, Unit, Range, State string
	Latest                    string
	LatestAt                  time.Time
	Lines                     []line
	Readings, Abnormal        int
	Min, Max, Mean            string
	Trend                     string // rising, falling, stable
	Dots                      []dot  // abnormal readings on the first line
}

type line struct{ Path string }

type dot struct {
	X, Y  string
	State string
}

type analysisView struct {
	Patient  Patient
	Age      int
	Days     int
	From, To time.Time
	Series   []series
	Readings int
	Abnormal int
	Critical int
}

func (vitalsAnalysis) Build(ctx context.Context, env UIEnv, raw json.RawMessage) (View, error) {
	var args struct {
		Days int `json:"days"`
	}
	if err := decode(raw, &args); err != nil {
		return View{}, err
	}
	days := args.Days
	if days <= 0 {
		days = 14
	}
	days = min(days, 90)
	p, err := componentPatient(ctx, env, raw)
	if err != nil {
		return View{}, err
	}
	vitals, err := env.Records.PatientVitals(ctx, p.ID, 500)
	if err != nil {
		return View{}, err
	}
	since := env.Now.AddDate(0, 0, -days)
	byLabel := map[string][]Vital{}
	var order []string
	for i := len(vitals) - 1; i >= 0; i-- { // oldest first
		v := vitals[i]
		if v.TakenAt.Before(since) {
			continue
		}
		if _, ok := byLabel[v.Label]; !ok {
			order = append(order, v.Label)
		}
		byLabel[v.Label] = append(byLabel[v.Label], v)
	}
	view := analysisView{Patient: p, Age: p.Age(env.Now), Days: days, From: since, To: env.Now}
	for _, label := range order {
		s := buildSeries(byLabel[label])
		view.Series = append(view.Series, s)
		view.Readings += s.Readings
		view.Abnormal += s.Abnormal
		if s.State == "critical" {
			view.Critical++
		}
	}
	return View{Title: "Vitals analysis · " + p.Name(), Data: view, Sources: []Source{p.Source()}}, nil
}

// buildSeries summarises one vital's readings (oldest first).
func buildSeries(vs []Vital) series {
	last := vs[len(vs)-1]
	s := series{Label: last.Label, Unit: last.Unit, Range: last.Range, State: last.State, Latest: last.Value, LatestAt: last.TakenAt, Readings: len(vs)}
	// values[k][i]: line k (0 = first number, 1 = diastolic), reading i (NaN when missing)
	values := [2][]float64{}
	lines := 1
	for _, v := range vs {
		n := numbers(v.Value)
		if len(n) > 1 {
			lines = 2
		}
		for k := 0; k < 2; k++ {
			x := math.NaN()
			if k < len(n) {
				x = n[k]
			}
			values[k] = append(values[k], x)
		}
		if v.State != "normal" {
			s.Abnormal++
		}
	}
	// One scale for every line so systolic and diastolic share an axis.
	lo, hi := math.Inf(1), math.Inf(-1)
	for k := 0; k < lines; k++ {
		for _, x := range values[k] {
			if !math.IsNaN(x) {
				lo, hi = math.Min(lo, x), math.Max(hi, x)
			}
		}
	}
	if math.IsInf(lo, 1) {
		return s // nothing numeric (e.g. free text): the card shows the latest value only
	}
	if hi-lo < 1e-9 {
		lo, hi = lo-1, hi+1
	}
	xAt := func(i int) float64 {
		if len(vs) == 1 {
			return chartW / 2
		}
		return chartPad + float64(i)*(chartW-2*chartPad)/float64(len(vs)-1)
	}
	yAt := func(x float64) float64 { return chartH - chartPad - (x-lo)*(chartH-2*chartPad)/(hi-lo) }
	for k := 0; k < lines; k++ {
		var b strings.Builder
		pen := "M"
		for i, x := range values[k] {
			if math.IsNaN(x) {
				pen = "M"
				continue
			}
			fmt.Fprintf(&b, "%s%.1f %.1f ", pen, xAt(i), yAt(x))
			pen = "L"
		}
		s.Lines = append(s.Lines, line{Path: strings.TrimSpace(b.String())})
	}
	for i, v := range vs {
		if v.State != "normal" && !math.IsNaN(values[0][i]) {
			s.Dots = append(s.Dots, dot{X: fmt.Sprintf("%.1f", xAt(i)), Y: fmt.Sprintf("%.1f", yAt(values[0][i])), State: v.State})
		}
	}
	// Statistics on the first line.
	var sum float64
	var n int
	mn, mx := math.Inf(1), math.Inf(-1)
	for _, x := range values[0] {
		if !math.IsNaN(x) {
			sum += x
			n++
			mn, mx = math.Min(mn, x), math.Max(mx, x)
		}
	}
	if n > 0 {
		s.Min, s.Max, s.Mean = num(mn), num(mx), num(sum/float64(n))
		s.Trend = trend(values[0])
	}
	return s
}

// trend compares the mean of the last third of the readings with the first third.
func trend(xs []float64) string {
	var clean []float64
	for _, x := range xs {
		if !math.IsNaN(x) {
			clean = append(clean, x)
		}
	}
	if len(clean) < 3 {
		return "stable"
	}
	k := len(clean) / 3
	mean := func(v []float64) float64 {
		t := 0.0
		for _, x := range v {
			t += x
		}
		return t / float64(len(v))
	}
	first, last := mean(clean[:k]), mean(clean[len(clean)-k:])
	switch d := (last - first) / math.Max(math.Abs(first), 1e-9); {
	case d > 0.05:
		return "rising"
	case d < -0.05:
		return "falling"
	}
	return "stable"
}

var numberRe = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)

// numbers reads the numbers of a vital's text value: "120/80" → [120 80], "38,2" → [38.2].
func numbers(s string) []float64 {
	var out []float64
	for _, m := range numberRe.FindAllString(s, 2) {
		if x, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", "."), 64); err == nil {
			out = append(out, x)
		}
	}
	return out
}

func num(x float64) string {
	if math.Abs(x-math.Round(x)) < 0.05 {
		return strconv.Itoa(int(math.Round(x)))
	}
	return strconv.FormatFloat(x, 'f', 1, 64)
}
