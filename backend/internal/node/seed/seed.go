// Package seed fills a node with the demo data of the web mocks
// (web/src/mocks/seed). Each module has a seeder; Run truncates and reruns them
// all in one transaction, so running it twice gives the same rows.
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

// ErrNotDemo refuses to seed a node that does not run with SAGA_DEMO=1.
var ErrNotDemo = errors.New("seed: refusing to run without SAGA_DEMO=1")

// Env is what every seeder shares.
type Env struct {
	Demo      bool
	Clock     domain.Clock
	IDs       domain.IDs
	Node      string               // NODE_ID: node-a, node-b, node-c
	ByMock    map[string]uuid.UUID // mock id (s-haddad, oran) -> UUIDv7, so references line up
	peerMocks map[string]bool      // mock hospitals played by a peer row
	now       time.Time
}

// mockByNode maps a node id to the mock hospital it plays in the demo.
var mockByNode = map[string]string{"node-a": "alger", "node-b": "oran", "node-c": "constantine"}

// peerID is the peers row of a mock hospital, if a node plays it here.
func (e *Env) peerID(mock string) (uuid.UUID, bool) {
	if _, ok := e.peerMocks[mock]; !ok {
		return uuid.UUID{}, false
	}
	id, ok := e.ByMock[mock]
	return id, ok
}

// id returns the UUID of a mock id, making one the first time.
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

// Run truncates the demo modules and seeds them again, in one transaction.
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
			{"truncate patients", func() error { return q.TruncatePatients(ctx) }},
			{"truncate platform", func() error { return q.TruncatePlatform(ctx) }},
			{"truncate identity", func() error { return q.TruncateIdentity(ctx) }},
			{"platform", func() error { return SeedPlatform(ctx, q, &env, self) }},
			{"identity", func() error { return SeedIdentity(ctx, q, &env) }},
			{"patients", func() error { return SeedPatients(ctx, q, &env, self) }},
			{"records", func() error { return SeedRecords(ctx, q, &env, self) }},
			{"audit", func() error { return SeedAudit(ctx, st, tx, &env) }},
		}
		for _, s := range steps {
			if err := s.run(); err != nil {
				return fmt.Errorf("seed %s: %w", s.name, err)
			}
		}
		return nil
	})
}
