package patients

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const PresenceTTL = 30 * time.Second

type Presence struct {
	StaffID uuid.UUID
	Name    string
	Editing bool
	Since   time.Time
	seen    time.Time
}

type presence struct {
	mu      sync.Mutex
	records map[uuid.UUID]map[uuid.UUID]Presence
}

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
