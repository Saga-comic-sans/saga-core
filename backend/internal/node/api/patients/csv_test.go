package patients

import (
	"slices"
	"testing"
)

func TestSafeCells(t *testing.T) {
	t.Parallel()
	got := safeCells([]string{"=HYPERLINK(\"x\")", "+1", "-2", "@SUM(A1)", "\tx", "\rx", "Amina", "", "0042-7781"})
	want := []string{"'=HYPERLINK(\"x\")", "'+1", "'-2", "'@SUM(A1)", "'\tx", "'\rx", "Amina", "", "0042-7781"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
