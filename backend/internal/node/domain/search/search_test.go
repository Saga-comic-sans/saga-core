package search_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/search"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type fake struct {
	search.Repo
	calls    int
	patients []search.Patient
	peers    []search.Peer
	replicas []search.Replica
	pattern  string
	requests []search.AccessRequest
	outbox   []search.OutboxEvent
	audits   []string
}

func (f *fake) Patients(_ context.Context, _ domain.Tx, pattern, _ string, _ int) ([]search.Patient, error) {
	f.calls++
	f.pattern = pattern
	return f.patients, nil
}
func (f *fake) LiveVersions(context.Context, domain.Tx, []uuid.UUID) ([]search.Version, error) {
	return nil, nil
}
func (f *fake) Peers(context.Context, domain.Tx) ([]search.Peer, error) { return f.peers, nil }
func (f *fake) OfflineMode(context.Context, domain.Tx) (bool, error)    { return false, nil }
func (f *fake) Replicas(context.Context, domain.Tx, string) ([]search.Replica, error) {
	return f.replicas, nil
}
func (f *fake) Resources(context.Context, domain.Tx, string, string, int) ([]search.Resource, error) {
	return nil, nil
}
func (f *fake) Workflows(context.Context, domain.Tx, string, int) ([]search.Workflow, error) {
	return nil, nil
}
func (f *fake) Peer(_ context.Context, _ domain.Tx, id uuid.UUID) (search.Peer, error) {
	for _, p := range f.peers {
		if p.ID == id {
			return p, nil
		}
	}
	return search.Peer{}, domain.ErrNotFound
}
func (f *fake) InsertAccessRequest(_ context.Context, _ domain.Tx, r search.AccessRequest) error {
	f.requests = append(f.requests, r)
	return nil
}
func (f *fake) InsertOutbox(_ context.Context, _ domain.Tx, e search.OutboxEvent) error {
	f.outbox = append(f.outbox, e)
	return nil
}
func (f *fake) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, nil)
}
func (f *fake) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	f.audits = append(f.audits, e.Action+"|"+e.Target)
	return nil
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

type seqIDs struct{}

func (seqIDs) New() uuid.UUID { return uuid.New() }

func setup() (*search.Service, *fake, context.Context) {
	f := &fake{}
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Nurse", Grants: []domain.Grant{{Action: "read", ObjectType: "patient", Scope: "hospital"}}})
	return search.NewService(f, f, f, fixedClock{}, seqIDs{}), f, ctx
}

func TestShortQueryDoesNotTouchTheRepo(t *testing.T) {
	s, f, ctx := setup()
	for _, q := range []string{"", " ", "a", " a "} {
		hits, err := s.Search(ctx, q, "cardiology")
		if err != nil || hits == nil || len(hits) != 0 {
			t.Fatalf("Search(%q) = %v, %v", q, hits, err)
		}
	}
	if f.calls != 0 || len(f.audits) != 0 {
		t.Fatalf("repo called %d times, audits %v", f.calls, f.audits)
	}
}

func TestPatternEscapesWildcards(t *testing.T) {
	s, f, ctx := setup()
	if _, err := s.Search(ctx, `50%_\`, "cardiology"); err != nil {
		t.Fatal(err)
	}
	if f.pattern != `%50\%\_\\%` {
		t.Fatalf("pattern = %s", f.pattern)
	}
}

func TestRemoteHitsForTheFirstPatient(t *testing.T) {
	s, f, ctx := setup()
	oran, lag, online := uuid.New(), uuid.New(), uuid.New()
	f.patients = []search.Patient{{ID: uuid.New(), First: "Amina", Last: "Belkacem", MRN: "1", NIN: "n1"}}
	f.peers = []search.Peer{{ID: uuid.New(), Name: "CHU Alger", IsSelf: true, Status: "local"}, {ID: oran, Name: "CHU Oran", Status: "online"},
		{ID: lag, Name: "EPH Laghouat", Status: "offline"}, {ID: online, Name: "CHU Tizi", Status: "online"}}
	f.replicas = []search.Replica{{ID: uuid.New(), PeerID: oran, AdmittedAt: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)}}
	hits, err := s.Search(ctx, "amina", "cardiology")
	if err != nil {
		t.Fatal(err)
	}
	var details []string
	for _, h := range hits {
		if h.Kind == "remote" {
			details = append(details, h.Title+"|"+h.Detail)
		}
	}
	want := []string{"Amina Belkacem at CHU Oran|Shared read-only · admission 2024", "Amina Belkacem at EPH Laghouat|Request access · offline node"}
	if len(details) != 2 || details[0] != want[0] || details[1] != want[1] {
		t.Fatalf("remote hits = %v", details)
	}
	if len(f.audits) != 1 || f.audits[0] != "searched|Patients" {
		t.Fatalf("audits = %v", f.audits)
	}
}

func TestRequestAccess(t *testing.T) {
	s, f, ctx := setup()
	online, offline, self := uuid.New(), uuid.New(), uuid.New()
	f.peers = []search.Peer{{ID: self, IsSelf: true}, {ID: online, Name: "CHU Oran", Status: "online"}, {ID: offline, Name: "EPH Laghouat", Status: "offline"}}
	for _, c := range []struct {
		name   string
		in     search.NewAccess
		status string
		err    error
	}{
		{"online peer is pending", search.NewAccess{HospitalID: online, PatientRef: "0042-7781", Reason: "Second opinion"}, "pending", nil},
		{"offline peer is queued", search.NewAccess{HospitalID: offline, PatientRef: "0042-7781", Reason: "Second opinion"}, "queued", nil},
		{"empty reason", search.NewAccess{HospitalID: online, PatientRef: "x"}, "", domain.ErrValidation},
		{"own hospital", search.NewAccess{HospitalID: self, PatientRef: "x", Reason: "y"}, "", domain.ErrValidation},
		{"unknown hospital", search.NewAccess{HospitalID: uuid.New(), PatientRef: "x", Reason: "y"}, "", domain.ErrNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := s.RequestAccess(ctx, c.in)
			if !errors.Is(err, c.err) || (c.err == nil && r.Status != c.status) {
				t.Fatalf("got %v, %v want %s, %v", r, err, c.status, c.err)
			}
		})
	}
	if len(f.requests) != 2 || len(f.outbox) != 2 || len(f.audits) != 2 || f.outbox[0].Type != "access.requested" {
		t.Fatalf("requests %d, outbox %d, audits %d", len(f.requests), len(f.outbox), len(f.audits))
	}
}

func TestDepartmentScopeHidesOtherDepartments(t *testing.T) {
	s, f, _ := setup()
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), DepartmentID: "icu",
		Grants: []domain.Grant{{Action: "read", ObjectType: "patient", Scope: "department"}}})
	f.patients = []search.Patient{{ID: uuid.New(), First: "Amina", Last: "A", MRN: "1", Dept: "icu"}, {ID: uuid.New(), First: "Amina", Last: "B", MRN: "2", Dept: "cardiology"}}
	hits, err := s.Search(ctx, "amina", "icu")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, h := range hits {
		if h.Kind == "patient" {
			titles = append(titles, h.Title)
		}
	}
	if len(titles) != 1 || titles[0] != "Amina A" {
		t.Fatalf("patient hits = %v", titles)
	}
}
