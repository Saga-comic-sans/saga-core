package patients

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// PresenceTTL is how long a heartbeat keeps a member on a record.
const PresenceTTL = 30 * time.Second

// Presence is one member with a record open on this node.
type Presence struct {
	StaffID uuid.UUID
	Name    string
	Editing bool
	Since   time.Time
	seen    time.Time
}

// presence keeps who has which record open, in memory.
// ponytail: node-local and lost on restart; presence is ephemeral and only
// shown on the home node. Move to the events channel when live co-editing lands.
type presence struct {
	mu      sync.Mutex
	records map[uuid.UUID]map[uuid.UUID]Presence
}

// Heartbeat marks the actor as having the record open and returns the others
// still present, by name. It is not audited: it reads nothing and writes no row.
func (s *Service) Heartbeat(ctx context.Context, patientID uuid.UUID, editing bool) ([]Presence, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.Patient(ctx, nil, patientID); err != nil {
		return nil, err
	}
	return s.presence.beat(patientID, a, editing, s.clock.Now()), nil
}

func (p *presence) beat(patientID uuid.UUID, a domain.Actor, editing bool, now time.Time) []Presence {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.records == nil {
		p.records = map[uuid.UUID]map[uuid.UUID]Presence{}
	}
	here := p.records[patientID]
	if here == nil {
		here = map[uuid.UUID]Presence{}
		p.records[patientID] = here
	}
	me, ok := here[a.StaffID]
	if !ok {
		me = Presence{StaffID: a.StaffID, Name: a.Name, Since: now}
	}
	me.Editing, me.seen = editing, now
	here[a.StaffID] = me

	others := []Presence{}
	for id, x := range here {
		switch {
		case now.Sub(x.seen) > PresenceTTL:
			delete(here, id)
		case id != a.StaffID:
			others = append(others, x)
		}
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Name < others[j].Name })
	return others
}
