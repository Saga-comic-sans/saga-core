package backups_test

import (
	"context"
	"errors"
	"testing"
	"time"

	backupsapi "github.com/hikiuzrx/saga/internal/node/api/backups"
	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain/backups"
)

type mesh struct{ err error }

func (m mesh) Backups(context.Context) ([]backups.MeshEntry, error) {
	at := time.Date(2026, 12, 12, 3, 18, 5, 0, time.UTC)
	return []backups.MeshEntry{{Node: "node-b", LatestBase: "base-1", LatestBaseAt: &at, Replicas: []backups.MeshReplica{{Node: "node-a", SafeWAL: "0000000100000000000000AA"}, {Node: "node-c"}}}}, m.err
}

type agent struct{}

func (agent) Status(context.Context) (backups.AgentStatus, error) {
	return backups.AgentStatus{QueueSize: 2, Replicas: []backups.Replica{{Node: "node-b", Lag: 2}}}, nil
}

type db struct{ timeline int }

func (d db) DatabaseTimeline(context.Context) (int, error) { return d.timeline, nil }

func TestGetBackupsMapsTheOverview(t *testing.T) {
	h := backupsapi.New(backups.NewService(backups.Deps{Node: "node-a", Mesh: mesh{}, Agent: agent{}, Database: db{timeline: 2}}))
	res, err := h.GetBackups(context.Background(), gen.GetBackupsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	o, ok := res.(gen.GetBackups200JSONResponse)
	if !ok {
		t.Fatalf("want 200, got %T", res)
	}
	if o.Node != "node-a" || !o.Restored || o.Timeline != 2 || !o.PdReachable || o.Agent == nil || o.Agent.QueueSize != 2 {
		t.Fatalf("overview: %+v", o)
	}
	if len(o.Hospitals) != 1 || o.Hospitals[0].LatestBase == nil || len(o.Hospitals[0].Replicas) != 2 {
		t.Fatalf("hospitals: %+v", o.Hospitals)
	}
	if r := o.Hospitals[0].Replicas; r[0].SafeWal == nil || r[1].SafeWal != nil {
		t.Fatalf("safeWal should be set only when known: %+v", r)
	}
}

func TestGetBackupsWithoutPD(t *testing.T) {
	h := backupsapi.New(backups.NewService(backups.Deps{Node: "node-a", Mesh: mesh{err: errors.New("down")}, Agent: agent{}, Database: db{timeline: 1}}))
	res, err := h.GetBackups(context.Background(), gen.GetBackupsRequestObject{})
	if err != nil {
		t.Fatal(err)
	}
	o := res.(gen.GetBackups200JSONResponse)
	if o.PdReachable || o.Hospitals == nil || len(o.Hospitals) != 0 {
		t.Fatalf("without PD: pdReachable=%v hospitals=%v (want false and an empty list, not null)", o.PdReachable, o.Hospitals)
	}
}
