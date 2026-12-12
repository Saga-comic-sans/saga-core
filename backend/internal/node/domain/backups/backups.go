package backups

import (
	"context"
	"sort"
	"time"
)

type Replica struct {
	Node string
	Lag  int
}

type AgentStatus struct {
	QueueSize              int
	OldestUnsafeAgeSeconds float64
	UnderReplicated        bool
	LastBaseBackupAt       *time.Time
	Replicas               []Replica
}

type MeshReplica struct {
	Node    string
	SafeWAL string
}

type MeshEntry struct {
	Node         string
	LatestBase   string
	LatestBaseAt *time.Time
	Replicas     []MeshReplica
}

type Overview struct {
	Node        string
	Timeline    int
	Restored    bool
	PDReachable bool
	Agent       *AgentStatus
	Hospitals   []MeshEntry
}

type Mesh interface {
	Backups(ctx context.Context) ([]MeshEntry, error)
}

type Agent interface {
	Status(ctx context.Context) (AgentStatus, error)
}

type Database interface {
	DatabaseTimeline(ctx context.Context) (int, error)
}

type Deps struct {
	Node     string
	Mesh     Mesh
	Agent    Agent
	Database Database
}

type Service struct{ d Deps }

func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	timeline, err := s.d.Database.DatabaseTimeline(ctx)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Node: s.d.Node, Timeline: timeline, Restored: timeline > 1}
	if mesh, err := s.d.Mesh.Backups(ctx); err == nil {
		out.PDReachable = true
		sort.Slice(mesh, func(i, j int) bool { return mesh[i].Node < mesh[j].Node })
		out.Hospitals = mesh
	}
	if a, err := s.d.Agent.Status(ctx); err == nil {
		out.Agent = &a
	}
	return out, nil
}
