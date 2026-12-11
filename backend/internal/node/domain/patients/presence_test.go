package patients

import (
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func TestPresenceBeat(t *testing.T) {
	t.Parallel()
	var p presence
	rec := uuid.New()
	haddad := domain.Actor{StaffID: uuid.New(), Name: "Dr. Yacine Haddad"}
	saidi := domain.Actor{StaffID: uuid.New(), Name: "Dr. Nadir Saidi"}
	t0 := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

	if got := p.beat(rec, haddad, false, t0); len(got) != 0 {
		t.Fatalf("alone on the record: got %v", got)
	}
	got := p.beat(rec, saidi, true, t0.Add(10*time.Second))
	if len(got) != 1 || got[0].Name != haddad.Name || got[0].Editing || !got[0].Since.Equal(t0) {
		t.Fatalf("Saidi sees %+v, want Haddad viewing since t0", got)
	}
	if got := p.beat(rec, haddad, true, t0.Add(20*time.Second)); len(got) != 1 || !got[0].Editing {
		t.Fatalf("Haddad sees %+v, want Saidi editing", got)
	}
	// Saidi's last beat was at +10 s: gone 30 s later.
	if got := p.beat(rec, haddad, false, t0.Add(41*time.Second)); len(got) != 0 {
		t.Fatalf("after the TTL: got %+v", got)
	}
	if got := p.beat(uuid.New(), saidi, false, t0); len(got) != 0 {
		t.Fatalf("another record: got %+v", got)
	}
}
