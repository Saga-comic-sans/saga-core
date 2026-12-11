package seed

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/store"
)

type hospital struct {
	id, name, city, wilaya           string
	lat, lng                         float64
	status                           string
	latencyMs, lastSyncMin, syncProg int // 0 latency/progress = none
	bedsFree, bedsTotal, oNeg, vents int
	sharedRes, sharedWf, departments int
}

// hospitals is web/src/mocks/seed/network.ts.
var hospitals = []hospital{
	{"alger", "CHU Alger", "Alger", "Alger", 36.75, 3.06, "local", 0, 0, 0, 12, 64, 8, 3, 5, 7, 7},
	{"oran", "CHU Oran", "Oran", "Oran", 35.7, -0.63, "online", 42, 1, 0, 18, 88, 12, 4, 9, 3, 9},
	{"tizi", "CHU Tizi Ouzou", "Tizi Ouzou", "Tizi Ouzou", 36.71, 4.05, "online", 28, 1, 0, 9, 52, 5, 2, 4, 3, 6},
	{"constantine", "CHU Constantine", "Constantine", "Constantine", 36.37, 6.61, "online", 61, 2, 0, 21, 96, 14, 6, 11, 4, 10},
	{"tlemcen", "CHU Tlemcen", "Tlemcen", "Tlemcen", 34.88, -1.32, "online", 57, 3, 0, 7, 48, 6, 2, 3, 2, 6},
	{"laghouat", "EPH Laghouat", "Laghouat", "Laghouat", 33.8, 2.87, "online", 88, 4, 0, 5, 30, 3, 1, 2, 2, 4},
	{"setif", "CHU Sétif", "Sétif", "Sétif", 36.19, 5.41, "syncing", 73, 6, 64, 11, 70, 9, 3, 6, 3, 8},
	{"annaba", "CHU Annaba", "Annaba", "Annaba", 36.9, 7.77, "offline", 0, 184, 0, 0, 58, 0, 0, 0, 2, 7},
}

// SeedPlatform gives the peers their display profiles and writes this node's
// settings. Peers themselves come from NODE_ID and PEERS (store.SyncPeers),
// never from the seed.
//
// This node's profile (name, city, coordinates, capacity) is its own data.
// The profiles of the other nodes are temporary demo data (profile_is_demo),
// until PD provides the static profile and gRPC the live capacity
// (docs/adr/005-no-replicas-targeted-sends.md). A peer without a mock
// hospital keeps its bare row.
func SeedPlatform(ctx context.Context, q *sqlc.Queries, env *Env, self string) error {
	byID := map[string]*hospital{}
	list := append([]hospital(nil), hospitals...)
	for i := range list {
		byID[list[i].id] = &list[i]
	}
	me := byID[self]
	if self != "alger" {
		// This node is always the one marked local.
		alger := byID["alger"]
		alger.status, alger.latencyMs, alger.lastSyncMin, alger.syncProg = me.status, me.latencyMs, me.lastSyncMin, me.syncProg
		me.status, me.latencyMs, me.lastSyncMin, me.syncProg = "local", 0, 0, 0
	}
	peers, err := q.ListPeers(ctx)
	if err != nil {
		return err
	}
	for _, p := range peers {
		mock, ok := mockByNode[p.NodeID]
		if p.IsSelf {
			mock, ok = self, true
		}
		if !ok {
			continue
		}
		h := byID[mock]
		env.ByMock[mock], env.peerMocks[mock] = p.ID, true
		params := sqlc.SetPeerProfileParams{
			NodeID: p.NodeID, Name: h.name, City: h.city, Wilaya: h.wilaya, Lat: &h.lat, Lng: &h.lng, Status: h.status,
			BedsFree: int32(h.bedsFree), BedsTotal: int32(h.bedsTotal), ONegUnits: int32(h.oNeg), Ventilators: int32(h.vents),
			SharedResources: int32(h.sharedRes), SharedWorkflows: int32(h.sharedWf), Departments: int32(h.departments),
			ProfileIsDemo: !p.IsSelf, UpdatedAt: env.now,
		}
		if h.latencyMs > 0 {
			params.LatencyMs = ptr32(h.latencyMs)
		}
		if h.syncProg > 0 {
			params.SyncProgress = ptr32(h.syncProg)
		}
		if h.status != "local" {
			params.LastSyncAt = pgtype.Timestamptz{Time: env.minutesAgo(h.lastSyncMin), Valid: true}
		}
		if _, err := q.SetPeerProfile(ctx, params); err != nil {
			return err
		}
	}
	return q.UpsertNodeSettings(ctx, sqlc.UpsertNodeSettingsParams{
		HospitalName: me.name, NodeID: env.Node, UpdatedAt: env.now,
	})
}

type auditSeed struct {
	actor, action, target string
	at                    func(*Env) time.Time
}

// audit is the audit log of web/src/mocks/seed/insights.ts.
var audit = []auditSeed{
	{"Dr. Yacine Haddad", "edited", "Amina Belkacem · Current treatment", func(e *Env) time.Time { return e.minutesAgo(12) }},
	{"Dr. Nadir Saidi", "commented on", "Amina Belkacem · Clinical notes", func(e *Env) time.Time { return e.minutesAgo(9) }},
	{"Leila Benali", "updated stock of", "O− packed red cells", func(e *Env) time.Time { return e.minutesAgo(20) }},
	{"Dr. Sofiane Rahmani", "published", "Blood transfer request (WF-014 v3)", func(e *Env) time.Time { return e.daysAgo(3, 11) }},
	{"Walid Mokrani", "invited", "Rania Djebbar to Cardiology", func(e *Env) time.Time { return e.daysAgo(4, 15) }},
	{"Dr. Yacine Haddad", "shared", "Amina Belkacem with CHU Oran (read-only)", func(e *Env) time.Time { return e.daysAgo(1, 16) }},
	{"System", "synced", "312 records with 6 hospitals", func(e *Env) time.Time { return e.daysAgo(1, 18) }},
	{"Karim Meziane", "lent", "Ventilator · Hamilton C3 to CHU Tlemcen", func(e *Env) time.Time { return e.daysAgo(2, 9) }},
	{"Walid Mokrani", "changed role of", "Mehdi Khelifi to Resident", func(e *Env) time.Time { return e.daysAgo(6, 10) }},
}

// SeedAudit writes the mock audit log through the real auditor, so the hash
// chain verifies. It runs after SeedIdentity: actors are staff.
func SeedAudit(ctx context.Context, st *store.Store, tx domain.Tx, env *Env) error {
	byName := map[string]string{}
	for _, s := range staff {
		byName[s.name] = s.id
	}
	for _, a := range audit {
		e := domain.AuditEntry{ActorName: a.actor, Action: a.action, Target: a.target, At: a.at(env)}
		if mock, ok := byName[a.actor]; ok {
			id := env.id(mock)
			e.ActorID = &id
		}
		if err := st.Record(ctx, tx, e); err != nil {
			return err
		}
	}
	return nil
}

func ptr32(v int) *int32 {
	x := int32(v)
	return &x
}
