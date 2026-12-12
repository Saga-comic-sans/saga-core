package events

import (
	"testing"

	"github.com/hikiuzrx/saga/internal/node/domain"
)

func TestAllowed(t *testing.T) {
	nurse := domain.Actor{Grants: []domain.Grant{{Action: "read", ObjectType: "patient", Scope: "department"}}}
	for name, want := range map[string]bool{
		domain.EventPatient: true, domain.EventResource: false, domain.EventRequest: false,
		domain.EventNotification: true, domain.EventSync: true,
	} {
		if got := allowed(nurse, name); got != want {
			t.Errorf("allowed(nurse, %q) = %v, want %v", name, got, want)
		}
	}
}
