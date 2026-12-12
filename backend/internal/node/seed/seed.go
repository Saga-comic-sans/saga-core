package seed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/store"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var ErrNotDemo = errors.New("seed: refusing to run without SAGA_DEMO=1")

type Env struct {
	Demo      bool
	Clock     domain.Clock
	IDs       domain.IDs
	Node      string
	ByMock    map[string]uuid.UUID
	peerMocks map[string]bool
	now       time.Time
}

var mockByNode = map[string]string{"node-a": "alger", "node-b": "oran", "node-c": "constantine"}

func (e *Env) peerID(mock string) (uuid.UUID, bool) {
	if _, ok := e.peerMocks[mock]; !ok {
		return uuid.UUID{}, false
	}
	id, ok := e.ByMock[mock]
	return id, ok
}

func (e *Env) id(mock string) uuid.UUID {
	if id, ok := e.ByMock[mock]; ok {
		return id
	}
	id := e.IDs.New()
	e.ByMock[mock] = id
	return id
}

func (e *Env) minutesAgo(m int) time.Time { return e.now.Add(-time.Duration(m) * time.Minute) }

func (e *Env) daysAgo(d, hour int) time.Time {
	y, mo, day := e.now.AddDate(0, 0, -d).Date()
	return time.Date(y, mo, day, hour, 0, 0, 0, e.now.Location())
}

func Run(ctx context.Context, st *store.Store, env Env) error {
	if !env.Demo {
		return ErrNotDemo
	}
	self, ok := mockByNode[env.Node]
	if !ok {
		return fmt.Errorf("seed: no demo hospital for NODE_ID %q (want node-a, node-b or node-c)", env.Node)
	}
	env.ByMock, env.peerMocks, env.now = map[string]uuid.UUID{}, map[string]bool{}, env.Clock.Now()
	return st.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		q := st.Q(tx)
		steps := []struct {
			name string
			run  func() error
		}{
			{"truncate workflows", func() error { return q.TruncateWorkflows(ctx) }},
			{"truncate patients", func() error { return q.TruncatePatients(ctx) }},
			{"truncate platform", func() error { return q.TruncatePlatform(ctx) }},
			{"truncate notifications", func() error { return q.TruncateNotifications(ctx) }},
			{"truncate resources", func() error { return q.TruncateResources(ctx) }},
			{"truncate identity", func() error { return q.TruncateIdentity(ctx) }},
			{"platform", func() error { return SeedPlatform(ctx, q, &env, self) }},
			{"identity", func() error { return SeedIdentity(ctx, q, &env) }},
			{"patients", func() error { return SeedPatients(ctx, q, &env, self) }},
			{"admission history", func() error { return SeedAdmissionHistory(ctx, q, &env, self) }},
			{"records", func() error { return SeedRecords(ctx, q, &env, self) }},
			{"audit", func() error { return SeedAudit(ctx, st, tx, &env) }},
			{"resources", func() error { return SeedResources(ctx, q, &env) }},
			{"workflows", func() error { return SeedWorkflows(ctx, q, &env) }},
			{"federated learning", func() error { return SeedFederated(ctx, q, &env) }},
			{"notifications", func() error { return SeedNotifications(ctx, q, &env) }},
		}
		for _, s := range steps {
			if err := s.run(); err != nil {
				return fmt.Errorf("seed %s: %w", s.name, err)
			}
		}
		return nil
	})
}
