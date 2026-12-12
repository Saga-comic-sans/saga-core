package store

import "testing"

func TestVital(t *testing.T) {
	for in, want := range map[string]float64{"112": 112, " 37.8 ": 37.8, "120/80": 120, "95": 95} {
		if got := vital(in); got == nil || *got != want {
			t.Errorf("vital(%q) = %v, want %v", in, got, want)
		}
	}
	for _, in := range []string{"", "n/a", "/80"} {
		if got := vital(in); got != nil {
			t.Errorf("vital(%q) = %v, want nil", in, *got)
		}
	}
}

func TestF64KeepsShortDecimals(t *testing.T) {
	if got := f64(36.6); got != 36.6 {
		t.Fatalf("f64(36.6) = %v", got)
	}
}
