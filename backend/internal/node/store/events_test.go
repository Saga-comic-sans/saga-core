package store

import (
	"testing"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// A notification for one member reaches only that member's streams.
func TestBroadcastFiltersPerStaff(t *testing.T) {
	t.Parallel()
	l := NewListener(nil, nil)
	a, b := uuid.New(), uuid.New()
	chA, cancelA := l.Subscribe(a)
	chB, cancelB := l.Subscribe(b)
	defer cancelB()

	l.Broadcast(domain.Event{Name: domain.EventNotification, ID: uuid.New(), StaffID: &a})
	l.Broadcast(domain.Event{Name: domain.EventResource, ID: uuid.New()})
	if len(chA) != 2 || len(chB) != 1 {
		t.Fatalf("a got %d, b got %d; want 2 and 1", len(chA), len(chB))
	}
	if e := <-chB; e.Name != domain.EventResource {
		t.Errorf("b got %s, want resource", e.Name)
	}
	cancelA()
	if _, ok := <-drain(chA); ok {
		t.Error("cancelled channel still open")
	}
	l.closeAll()
	if _, ok := <-drain(chB); ok {
		t.Error("closeAll left a channel open")
	}
	if ch, _ := l.Subscribe(a); ch == nil {
		t.Error("subscribe after close returned nil")
	}
}

func drain(ch <-chan domain.Event) <-chan domain.Event {
	for len(ch) > 0 {
		<-ch
	}
	return ch
}

// A stream that lags behind gets a sync instead of silently missing events.
func TestBroadcastOverflowBecomesSync(t *testing.T) {
	t.Parallel()
	l := NewListener(nil, nil)
	ch, cancel := l.Subscribe(uuid.New())
	defer cancel()
	for range subBuffer + 5 {
		l.Broadcast(domain.Event{Name: domain.EventResource})
	}
	sync := false
	for len(ch) > 0 {
		if (<-ch).Name == domain.EventSync {
			sync = true
		}
	}
	if !sync {
		t.Error("no sync event after the buffer overflowed")
	}
}
