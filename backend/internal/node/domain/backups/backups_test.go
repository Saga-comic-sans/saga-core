package backups_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hikiuzrx/saga/internal/node/domain/backups"
)

type fakeMesh struct {
	entries []backups.MeshEntry
	err     error
}

func (f fakeMesh) Backups(context.Context) ([]backups.MeshEntry, error) { return f.entries, f.err }

type fakeAgent struct {
	status backups.AgentStatus
	err    error
}

func (f fakeAgent) Status(context.Context) (backups.AgentStatus, error) { return f.status, f.err }

type fakeDB struct {
	timeline int
	err      error
}

func (f fakeDB) DatabaseTimeline(context.Context) (int, error) { return f.timeline, f.err }

var errDown = errors.New("down")

func TestOverview(t *testing.T) {
	mesh := []backups.MeshEntry{{Node: "node-c"}, {Node: "node-a"}}
	tests := []struct {
		name       string
		deps       backups.Deps
		wantErr    bool
		restored   bool
		pd         bool
		agent      bool
		firstHosp  string
		hospitals  int
		timelineIs int
	}{
		{name: "everything up, never restored", deps: backups.Deps{Mesh: fakeMesh{entries: mesh}, Agent: fakeAgent{}, Database: fakeDB{timeline: 1}},
			pd: true, agent: true, firstHosp: "node-a", hospitals: 2, timelineIs: 1},
		{name: "restored database is on a later timeline", deps: backups.Deps{Mesh: fakeMesh{entries: mesh}, Agent: fakeAgent{}, Database: fakeDB{timeline: 2}},
			restored: true, pd: true, agent: true, firstHosp: "node-a", hospitals: 2, timelineIs: 2},
		{name: "PD away: no mesh, still answers", deps: backups.Deps{Mesh: fakeMesh{err: errDown}, Agent: fakeAgent{}, Database: fakeDB{timeline: 1}},
			agent: true, timelineIs: 1},
		{name: "agent away: no agent, still answers", deps: backups.Deps{Mesh: fakeMesh{entries: mesh}, Agent: fakeAgent{err: errDown}, Database: fakeDB{timeline: 1}},
			pd: true, firstHosp: "node-a", hospitals: 2, timelineIs: 1},
		{name: "own database down is an error", deps: backups.Deps{Mesh: fakeMesh{entries: mesh}, Agent: fakeAgent{}, Database: fakeDB{err: errDown}},
			wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.deps.Node = "node-a"
			got, err := backups.NewService(tt.deps).Overview(context.Background())
			if tt.wantErr {
				if err == nil {
					t.Fatal("want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Overview: %v", err)
			}
			if got.Restored != tt.restored || got.PDReachable != tt.pd || (got.Agent != nil) != tt.agent || got.Timeline != tt.timelineIs {
				t.Fatalf("got restored=%v pd=%v agent=%v timeline=%d", got.Restored, got.PDReachable, got.Agent != nil, got.Timeline)
			}
			if len(got.Hospitals) != tt.hospitals {
				t.Fatalf("hospitals = %d, want %d", len(got.Hospitals), tt.hospitals)
			}
			if tt.hospitals > 0 && got.Hospitals[0].Node != tt.firstHosp {
				t.Fatalf("hospitals not sorted: first is %s", got.Hospitals[0].Node)
			}
		})
	}
}
