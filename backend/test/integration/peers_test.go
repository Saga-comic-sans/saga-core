//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/store"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/ids"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func TestSyncPeers(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	db := store.New(e.pool, ids.UUIDv7{})
	now := time.Now()

	type row struct {
		grpc, nats string
		removed    bool
		self       bool
	}
	peers := func() map[string]row {
		t.Helper()
		rows, err := e.pool.Query(ctx, "SELECT node_id, grpc_addr, nats_url, removed_at IS NOT NULL, is_self FROM peers")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]row{}
		for rows.Next() {
			var id string
			var r row
			if err := rows.Scan(&id, &r.grpc, &r.nats, &r.removed, &r.self); err != nil {
				t.Fatal(err)
			}
			out[id] = r
		}
		return out
	}
	idOf := func(node string) string { return e.hospital(t, node) }

	// After setup: self plus PEERS, nothing removed.
	got := peers()
	if len(got) != 3 || !got["node-a"].self || got["node-b"].removed || got["node-c"].grpc != "grpc.node-c.saga:9090" {
		t.Fatalf("after setup: %+v", got)
	}
	bID := idOf("node-b")

	// node-b moves, node-c leaves, node-d joins.
	moved := []config.Peer{
		{NodeID: "node-b", GRPCAddr: "10.0.0.2:9090", NATSURL: "tls://10.0.0.2:4222"},
		{NodeID: "node-d", GRPCAddr: "grpc.node-d.saga:9090", NATSURL: "nats://nats.node-d.saga:4222"},
	}
	if err := db.SyncPeers(ctx, "node-a", moved, now); err != nil {
		t.Fatal(err)
	}
	got = peers()
	switch {
	case got["node-b"].grpc != "10.0.0.2:9090" || got["node-b"].nats != "tls://10.0.0.2:4222":
		t.Fatalf("node-b addresses not updated: %+v", got["node-b"])
	case idOf("node-b") != bID:
		t.Fatal("node-b got a new id; an update must keep the row")
	case !got["node-c"].removed:
		t.Fatal("node-c left PEERS but is not marked removed")
	case got["node-d"].removed || got["node-d"].grpc != "grpc.node-d.saga:9090":
		t.Fatalf("node-d not inserted: %+v", got["node-d"])
	case len(got) != 4:
		t.Fatalf("a peer row was deleted: %+v", got)
	}
	_, list := e.signedIn(t, admin).do("GET", "/hospitals", nil)
	if n := len(list["list"].([]any)); n != 3 {
		t.Fatalf("/hospitals lists %d nodes, want 3 (self, node-b, node-d)", n)
	}

	// node-c comes back: restored, same row.
	cID := idOf("node-c")
	if err := db.SyncPeers(ctx, "node-a", append(moved, testPeers[1]), now); err != nil {
		t.Fatal(err)
	}
	if got = peers(); got["node-c"].removed || idOf("node-c") != cID {
		t.Fatalf("node-c not restored in place: %+v", got["node-c"])
	}

	// NODE_ID changes: the self row is renamed, not duplicated.
	selfID := idOf("node-a")
	if err := db.SyncPeers(ctx, "node-z", testPeers, now); err != nil {
		t.Fatal(err)
	}
	if got = peers(); !got["node-z"].self || idOf("node-z") != selfID {
		t.Fatalf("self row not renamed: %+v", got)
	}
	if err := db.SyncPeers(ctx, "node-a", testPeers, now); err != nil {
		t.Fatal(err)
	}
}

func TestSignRecordVersionLock(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	q := sqlc.New(e.pool)
	var id uuid.UUID
	var version int64
	err := e.pool.QueryRow(ctx, "SELECT id, version FROM record_versions WHERE signed_at IS NULL LIMIT 1").Scan(&id, &version)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(v int64) int64 {
		t.Helper()
		n, err := q.SignRecordVersion(ctx, sqlc.SignRecordVersionParams{
			ID: id, SignedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true}, Version: v,
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if sign(version) != 1 {
		t.Fatal("sign with the current version must update one row")
	}
	if sign(version) != 0 {
		t.Fatal("sign with a stale version must update nothing")
	}
	if sign(version+1) != 1 {
		t.Fatal("the version must have been incremented")
	}
}
