package backups

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain/backups"
)

type Backups struct{ svc *backups.Service }

func New(svc *backups.Service) *Backups { return &Backups{svc: svc} }

func (h *Backups) GetBackups(ctx context.Context, _ gen.GetBackupsRequestObject) (gen.GetBackupsResponseObject, error) {
	o, err := h.svc.Overview(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetBackups200JSONResponse{
		Node: o.Node, Timeline: o.Timeline, Restored: o.Restored, PdReachable: o.PDReachable,
		Hospitals: make([]gen.BackupMeshEntry, 0, len(o.Hospitals)),
	}
	if a := o.Agent; a != nil {
		st := gen.BackupAgentStatus{
			QueueSize: a.QueueSize, OldestUnsafeAgeSeconds: float32(a.OldestUnsafeAgeSeconds),
			UnderReplicated: a.UnderReplicated, LastBaseBackupAt: a.LastBaseBackupAt,
		}
		st.Replicas = make([]struct {
			Lag  int    `json:"lag"`
			Node string `json:"node"`
		}, len(a.Replicas))
		for i, r := range a.Replicas {
			st.Replicas[i].Node, st.Replicas[i].Lag = r.Node, r.Lag
		}
		out.Agent = &st
	}
	for _, e := range o.Hospitals {
		m := gen.BackupMeshEntry{Node: e.Node, LatestBaseAt: e.LatestBaseAt}
		if e.LatestBase != "" {
			b := e.LatestBase
			m.LatestBase = &b
		}
		m.Replicas = make([]struct {
			Node    string  `json:"node"`
			SafeWal *string `json:"safeWal,omitempty"`
		}, len(e.Replicas))
		for i, r := range e.Replicas {
			m.Replicas[i].Node = r.Node
			if r.SafeWAL != "" {
				w := r.SafeWAL
				m.Replicas[i].SafeWal = &w
			}
		}
		out.Hospitals = append(out.Hospitals, m)
	}
	return out, nil
}
