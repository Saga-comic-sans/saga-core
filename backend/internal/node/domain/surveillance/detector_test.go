package surveillance

import (
	"math"
	"testing"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	cases := []struct {
		code string
		want Syndrome
		ok   bool
	}{
		{"J11.1", Respiratory, true},
		{"j18.9", Respiratory, true},
		{"J21.9", Respiratory, true},
		{"U07.1", Respiratory, true},
		{"J45.9", "", false}, // asthma is chronic, not an infection
		{"J96.0", "", false},
		{"A09", Gastrointestinal, true},
		{"A08.4", Gastrointestinal, true},
		{"A41.9", FeverSepsis, true},
		{"R50.9", FeverSepsis, true},
		{"B05.9", Rash, true},
		{"G03.9", Neurological, true},
		{"A39.0", Neurological, true},
		{"I21.4", "", false},
		{"", "", false},
		{"J1", "", false},
	}
	for _, c := range cases {
		got, ok := Classify(c.code)
		if got != c.want || ok != c.ok {
			t.Errorf("Classify(%q) = %q, %v; want %q, %v", c.code, got, ok, c.want, c.ok)
		}
	}
}

func TestEvaluate(t *testing.T) {
	t.Parallel()
	flat := func(last int) []int { return []int{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, last} }
	cases := []struct {
		name   string
		counts []int
		level  Level
		ready  bool
	}{
		{"too short for a baseline", []int{1, 2, 30}, LevelNormal, false},
		{"steady", flat(5), LevelNormal, true},
		// mean 5, spread floored at sqrt(5) = 2.24: 10 is score 2.24
		{"small rise is watch", flat(10), LevelWatch, true},
		{"large rise is alert", flat(13), LevelAlert, true},
		{"drop is normal", flat(0), LevelNormal, true},
		// mean 0: spread floored at 1, so 3 scores 3 but stays under the minimum count
		{"tiny counts never alert", []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3}, LevelWatch, true},
		// the guard keeps the start of an outbreak out of the baseline
		{"guard window ignored", []int{2, 2, 2, 2, 2, 2, 2, 2, 9, 12, 14}, LevelAlert, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := Evaluate(c.counts)
			if e.Level != c.level || e.Ready != c.ready {
				t.Fatalf("Evaluate(%v) = %+v; want level %s, ready %v", c.counts, e, c.level, c.ready)
			}
			if e.Observed != c.counts[len(c.counts)-1] {
				t.Fatalf("observed %d, want the last window", e.Observed)
			}
		})
	}
}

func TestEvaluateNumbers(t *testing.T) {
	t.Parallel()
	e := Evaluate([]int{9, 4, 6, 4, 6, 4, 6, 4, 6, 9, 9, 18})
	// baseline = windows 2..8 = 6 4 6 4 6 4 6: mean 36/7, sd 1.07 < sqrt(mean) 2.27
	mean := 36.0 / 7
	spread := math.Sqrt(mean)
	if math.Abs(e.Expected-mean) > 1e-9 || math.Abs(e.Score-(18-mean)/spread) > 1e-9 || math.Abs(e.Threshold-(mean+3*spread)) > 1e-9 {
		t.Fatalf("got %+v", e)
	}
	if e.Level != LevelAlert || severity(e.Score) != "high" {
		t.Fatalf("level %s, severity %s", e.Level, severity(e.Score))
	}
}
