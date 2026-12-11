// Package search is ⌘K search over this node's patients, records, resources
// and workflows plus the hospitals of the network and the copies they shared,
// and the "Request access" action for records held elsewhere.
package search

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Hit groups, in display order.
const (
	GroupPatients  = "Patients"
	GroupRecords   = "Records & results"
	GroupNetwork   = "Across the network"
	GroupResources = "Resources"
	GroupWorkflows = "Workflows"
)

// Limits per group, and the shortest query that searches.
const (
	MinQuery     = 2
	maxQuery     = 100
	maxPatients  = 4
	maxRecords   = 2
	maxHospitals = 3
	maxRemote    = 3
	maxResources = 3
	maxWorkflows = 3
)

// Hit is one result row.
type Hit struct {
	ID, Group, Title, Detail, Href, Kind string
}

// Patient is a patient of this node matching the query.
type Patient struct {
	ID                           uuid.UUID
	First, Last, MRN, Ward, Dept string
	NIN                          string
	Bed                          string
}

// Name is "First Last".
func (p Patient) Name() string { return p.First + " " + p.Last }

// Version is the live record version of a patient.
type Version struct {
	PatientID uuid.UUID
	Number    int
	Author    string
}

// Peer is a hospital of the network.
type Peer struct {
	ID                       uuid.UUID
	Node, Name, City, Status string
	IsSelf                   bool
}

// Replica is a copy of a patient another hospital shared with this node.
type Replica struct {
	ID, PeerID uuid.UUID
	AdmittedAt time.Time
}

// Resource and Workflow are the rows the search shows.
type (
	Resource struct {
		ID                 uuid.UUID
		Code, Name, Status string
	}
	Workflow struct {
		ID                  uuid.UUID
		Code, Title, Danger string
	}
)

// AccessRequest is a request for a record held by another node.
type AccessRequest struct {
	ID          uuid.UUID
	PatientRef  string
	HolderID    uuid.UUID
	RequestedBy uuid.UUID
	Reason      string
	Status      string // pending, or queued when the holder is offline
	CreatedAt   time.Time
}

// OutboxEvent is a row for the relay; see patients.OutboxEvent.
type OutboxEvent struct {
	ID            uuid.UUID
	Aggregate     string
	AggregateID   uuid.UUID
	Version       int
	HLC           int64
	Type          string
	SchemaVersion int
	Data          []byte
	ToPeers       []uuid.UUID
	At            time.Time
}

// Repo is what the search module needs from storage.
type Repo interface {
	// Patients matches pattern (a lower-case LIKE pattern) on name, MRN and CNAS, the department dept first.
	Patients(ctx context.Context, tx domain.Tx, pattern, dept string, limit int) ([]Patient, error)
	LiveVersions(ctx context.Context, tx domain.Tx, ids []uuid.UUID) ([]Version, error)
	Peers(ctx context.Context, tx domain.Tx) ([]Peer, error)
	OfflineMode(ctx context.Context, tx domain.Tx) (bool, error)
	Replicas(ctx context.Context, tx domain.Tx, nin string) ([]Replica, error)
	Resources(ctx context.Context, tx domain.Tx, dept, pattern string, limit int) ([]Resource, error)
	Workflows(ctx context.Context, tx domain.Tx, pattern string, limit int) ([]Workflow, error)
	Peer(ctx context.Context, tx domain.Tx, id uuid.UUID) (Peer, error)
	InsertAccessRequest(ctx context.Context, tx domain.Tx, r AccessRequest) error
	InsertOutbox(ctx context.Context, tx domain.Tx, e OutboxEvent) error
}

// Service runs the search use cases.
type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	clock domain.Clock
	ids   domain.IDs
}

// NewService wires the search module.
func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, ids domain.IDs) *Service {
	return &Service{txr: txr, repo: repo, audit: audit, clock: clock, ids: ids}
}

// pattern lower-cases q and escapes LIKE wildcards: a substring match.
func pattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(q)) + "%"
}

// Search returns the hits for q, grouped in display order. A query shorter than
// MinQuery returns nothing and does not touch the database. One "searched"
// audit row is written per query that returned patients (the text is not stored).
func (s *Service) Search(ctx context.Context, q, dept string) ([]Hit, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	q = strings.TrimSpace(q)
	if len([]rune(q)) < MinQuery {
		return []Hit{}, nil
	}
	if r := []rune(q); len(r) > maxQuery {
		q = string(r[:maxQuery])
	}
	pat := pattern(q)
	hits := []Hit{}

	pts, err := s.repo.Patients(ctx, nil, pat, dept, maxPatients)
	if err != nil {
		return nil, err
	}
	for _, p := range pts {
		detail := "MRN " + p.MRN
		if p.Ward != "" {
			detail += " · " + p.Ward
		}
		if p.Bed != "" {
			detail += " · " + p.Bed
		}
		hits = append(hits, Hit{ID: p.ID.String(), Group: GroupPatients, Title: p.Name(), Detail: detail, Href: "/patients/" + p.ID.String(), Kind: "patient"})
	}

	if len(pts) > 0 {
		top := pts
		if len(top) > maxRecords {
			top = top[:maxRecords]
		}
		ids := make([]uuid.UUID, len(top))
		for i, p := range top {
			ids[i] = p.ID
		}
		vs, err := s.repo.LiveVersions(ctx, nil, ids)
		if err != nil {
			return nil, err
		}
		byPatient := map[uuid.UUID]Version{}
		for _, v := range vs {
			byPatient[v.PatientID] = v
		}
		for _, p := range top {
			v, ok := byPatient[p.ID]
			if !ok {
				continue
			}
			hits = append(hits, Hit{ID: p.ID.String() + "-rec", Group: GroupRecords, Title: "Medical record · " + p.Name(),
				Detail: fmt.Sprintf("v%d · edited by %s", v.Number, v.Author), Href: "/patients/" + p.ID.String(), Kind: "record"})
		}
	}

	peers, err := s.repo.Peers(ctx, nil)
	if err != nil {
		return nil, err
	}
	offlineAll, err := s.repo.OfflineMode(ctx, nil)
	if err != nil {
		return nil, err
	}
	status := func(p Peer) string {
		if offlineAll && !p.IsSelf {
			return "offline"
		}
		return p.Status
	}
	if len(pts) > 0 {
		remote, err := s.remote(ctx, pts[0], peers, status)
		if err != nil {
			return nil, err
		}
		hits = append(hits, remote...)
	}
	lq, n := strings.ToLower(q), 0
	for _, p := range peers {
		if n == maxHospitals {
			break
		}
		if p.IsSelf || !(strings.Contains(strings.ToLower(p.Name), lq) || strings.Contains(strings.ToLower(p.City), lq)) {
			continue
		}
		n++
		hits = append(hits, Hit{ID: p.ID.String(), Group: GroupNetwork, Title: p.Name, Detail: p.Node + " · " + status(p), Href: "/network?h=" + p.ID.String(), Kind: "hospital"})
	}

	rs, err := s.repo.Resources(ctx, nil, dept, pat, maxResources)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		hits = append(hits, Hit{ID: r.ID.String(), Group: GroupResources, Title: r.Name, Detail: r.Code + " · " + r.Status, Href: "/resources", Kind: "resource"})
	}
	ws, err := s.repo.Workflows(ctx, nil, pat, maxWorkflows)
	if err != nil {
		return nil, err
	}
	for _, w := range ws {
		hits = append(hits, Hit{ID: w.ID.String(), Group: GroupWorkflows, Title: w.Title, Detail: w.Code + " · " + w.Danger, Href: "/workflows/" + w.ID.String(), Kind: "workflow"})
	}

	if len(pts) > 0 {
		if err := s.auditSearch(ctx); err != nil {
			return nil, err
		}
	}
	return hits, nil
}

// remote lists, for the first patient, the copies other hospitals shared with
// this node and, for each offline peer holding none, a "Request access" hit.
func (s *Service) remote(ctx context.Context, p Patient, peers []Peer, status func(Peer) string) ([]Hit, error) {
	var replicas []Replica
	if p.NIN != "" {
		var err error
		if replicas, err = s.repo.Replicas(ctx, nil, p.NIN); err != nil {
			return nil, err
		}
	}
	shared := map[uuid.UUID]Replica{}
	for _, r := range replicas {
		shared[r.PeerID] = r
	}
	var hits []Hit
	for _, peer := range peers {
		if len(hits) == maxRemote {
			break
		}
		if peer.IsSelf {
			continue
		}
		if r, ok := shared[peer.ID]; ok {
			hits = append(hits, Hit{ID: peer.ID.String() + "-" + p.ID.String(), Group: GroupNetwork, Title: p.Name() + " at " + peer.Name,
				Detail: fmt.Sprintf("Shared read-only · admission %d", r.AdmittedAt.Year()), Href: "/patients/" + r.ID.String(), Kind: "remote"})
		} else if status(peer) == "offline" {
			hits = append(hits, Hit{ID: peer.ID.String() + "-" + p.ID.String(), Group: GroupNetwork, Title: p.Name() + " at " + peer.Name,
				Detail: "Request access · offline node", Href: "/network", Kind: "remote"})
		}
	}
	return hits, nil
}

func (s *Service) auditSearch(ctx context.Context) error {
	a, _ := domain.ActorFrom(ctx)
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		return s.audit.Record(ctx, tx, a.Entry(now, "searched", "Patients"))
	})
}

// NewAccess is the input of RequestAccess.
type NewAccess struct {
	HospitalID uuid.UUID
	PatientRef string
	Reason     string
}

// RequestAccess asks another hospital for a record it holds. The row is
// queued when that hospital is offline (it is sent on reconnect), else pending;
// access.requested goes to the outbox in the same transaction as the audit row.
func (s *Service) RequestAccess(ctx context.Context, in NewAccess) (AccessRequest, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return AccessRequest{}, err
	}
	in.PatientRef, in.Reason = strings.TrimSpace(in.PatientRef), strings.TrimSpace(in.Reason)
	fields := map[string]string{}
	if in.PatientRef == "" || len(in.PatientRef) > 64 {
		fields["patientRef"] = "Give the patient id or MRN, up to 64 characters"
	}
	if in.Reason == "" || len([]rune(in.Reason)) > 500 {
		fields["reason"] = "Give a reason, up to 500 characters"
	}
	if len(fields) > 0 {
		return AccessRequest{}, &domain.ValidationError{Fields: fields}
	}
	peer, err := s.repo.Peer(ctx, nil, in.HospitalID)
	if err != nil {
		return AccessRequest{}, err
	}
	if peer.IsSelf {
		return AccessRequest{}, domain.Invalid("hospitalId", "This is your own hospital")
	}
	offline, err := s.repo.OfflineMode(ctx, nil)
	if err != nil {
		return AccessRequest{}, err
	}
	now := s.clock.Now()
	r := AccessRequest{ID: s.ids.New(), PatientRef: in.PatientRef, HolderID: peer.ID, RequestedBy: a.StaffID, Reason: in.Reason, Status: "pending", CreatedAt: now}
	if offline || peer.Status == "offline" {
		r.Status = "queued"
	}
	data, err := json.Marshal(map[string]any{"id": r.ID, "patientRef": r.PatientRef, "reason": r.Reason, "requestedAt": now})
	if err != nil {
		return AccessRequest{}, err
	}
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.repo.InsertAccessRequest(ctx, tx, r); err != nil {
			return err
		}
		ev := OutboxEvent{ID: s.ids.New(), Aggregate: "access_request", AggregateID: r.ID, Version: 1, HLC: now.UnixMilli(), Type: "access.requested",
			SchemaVersion: 1, Data: data, ToPeers: []uuid.UUID{peer.ID}, At: now}
		if err := s.repo.InsertOutbox(ctx, tx, ev); err != nil {
			return err
		}
		e := a.Entry(now, "requested access to", in.PatientRef+" at "+peer.Name)
		e.ObjectType, e.ObjectID = "access_request", &r.ID
		return s.audit.Record(ctx, tx, e)
	})
	return r, err
}
