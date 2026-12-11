package surveillance

import "math"

// The detector is the CDC EARS C2 method on 24 h windows: the last window is
// compared with the mean and spread of a 7-window baseline that ends 2 windows
// earlier (the guard keeps the start of an outbreak out of its own baseline).
// It is a statistical threshold on counts, not a trained model.
const (
	Method       = "ears_c2"
	WindowHours  = 24
	SeriesLength = 21 // windows kept for the trend chart
	baseline     = 7
	guard        = 2
	alertScore   = 3.0 // open an alert at or above this score
	clearScore   = 2.0 // a live alert resolves below this score
	highScore    = 5.0 // severity high at or above this score
	minObserved  = 5   // never alert on fewer admissions than this
)

// Level is the state of one syndrome's signal.
type Level string

// Signal levels.
const (
	LevelNormal Level = "normal"
	LevelWatch  Level = "watch"
	LevelAlert  Level = "alert"
)

// Evaluation is the detector's reading of the last window of a series.
type Evaluation struct {
	Observed  int
	Expected  float64 // baseline mean
	Threshold float64 // smallest count that reaches the alert score
	Score     float64
	Level     Level
	Ready     bool // false when the series is too short to have a baseline
}

// Evaluate reads the last window of counts (oldest first). The spread is the
// baseline standard deviation, floored at the Poisson spread sqrt(mean) and at
// 1, so a flat or sparse baseline does not make every small rise an alert.
func Evaluate(counts []int) Evaluation {
	n := len(counts)
	if n == 0 {
		return Evaluation{Level: LevelNormal}
	}
	e := Evaluation{Observed: counts[n-1], Level: LevelNormal}
	if n < baseline+guard+1 {
		return e
	}
	base := counts[n-1-guard-baseline : n-1-guard]
	var sum float64
	for _, c := range base {
		sum += float64(c)
	}
	mean := sum / baseline
	var sq float64
	for _, c := range base {
		d := float64(c) - mean
		sq += d * d
	}
	spread := max(math.Sqrt(sq/(baseline-1)), math.Sqrt(mean), 1)
	e.Expected = mean
	e.Threshold = mean + alertScore*spread
	e.Score = (float64(e.Observed) - mean) / spread
	e.Ready = true
	switch {
	case e.Score >= alertScore && e.Observed >= minObserved:
		e.Level = LevelAlert
	case e.Score >= clearScore:
		e.Level = LevelWatch
	}
	return e
}

// severity is high for a very strong signal, moderate otherwise.
func severity(score float64) string {
	if score >= highScore {
		return "high"
	}
	return "moderate"
}
