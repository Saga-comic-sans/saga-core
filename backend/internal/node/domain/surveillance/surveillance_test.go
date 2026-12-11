package surveillance_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/surveillance"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// memRepo keeps the counts and the alerts in memory.
type memRepo struct {
	self   surveillance.Hospital
	counts []surveillance.WindowCount
	alerts map[uuid.UUID]surveillance.Alert
}

func (r *memRepo) LockScan(context.Context, domain.Tx) error { return nil }

func (r *memRepo) SelfHospital(context.Context, domain.Tx) (surveillance.Hospital, error) {
	return r.self, nil
}

func (r *memRepo) CountAdmissions(context.Context, domain.Tx, uuid.UUID, time.Time, time.Time) ([]surveillance.WindowCount, error) {
	return r.counts, nil
}

func (r *memRepo) LiveAlertsOf(_ context.Context, _ domain.Tx, home uuid.UUID) ([]surveillance.Alert, error) {
	var out []surveillance.Alert
	for _, a := range r.alerts {
		if a.Hospital.ID == home && a.Live() {
			out = append(out, a)
		}
	}
	return out, nil
}

func (r *memRepo) RecentlyDismissed(_ context.Context, _ domain.Tx, home uuid.UUID, s surveillance.Syndrome, since time.Time) (bool, error) {
	for _, a := range r.alerts {
		if a.Hospital.ID == home && a.Syndrome == s && a.Status == surveillance.StatusDismissed && a.ClosedAt.After(since) {
			return true, nil
		}
	}
	return false, nil
}

func (r *memRepo) InsertAlert(_ context.Context, _ domain.Tx, a surveillance.Alert) error {
	r.alerts[a.ID] = a
	return nil
}

func (r *memRepo) UpdateAlert(_ context.Context, _ domain.Tx, a surveillance.Alert, _ time.Time) error {
	if cur, ok := r.alerts[a.ID]; !ok || cur.Version != a.Version {
		return domain.ErrConflict
	}
	a.Version++
	r.alerts[a.ID] = a
	return nil
}

func (r *memRepo) Alert(_ context.Context, _ domain.Tx, id uuid.UUID) (surveillance.Alert, error) {
	a, ok := r.alerts[id]
	if !ok {
		return surveillance.Alert{}, domain.ErrNotFound
	}
	return a, nil
}

func (r *memRepo) ListAlerts(context.Context, domain.Tx, bool, int) ([]surveillance.Alert, error) {
	out := make([]surveillance.Alert, 0, len(r.alerts))
	for _, a := range r.alerts {
		out = append(out, a)
	}
	return out, nil
}

type passTx struct{}

func (passTx) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, nil)
}

type auditLog struct{ entries []domain.AuditEntry }

func (l *auditLog) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	l.entries = append(l.entries, e)
	return nil
}

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { return c.t }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

// recordNet remembers what would have been sent to the other hospitals.
type recordNet struct{ sent []surveillance.Alert }

func (n *recordNet) Publish(_ context.Context, alerts []surveillance.Alert) error {
	n.sent = append(n.sent, alerts...)
	return nil
}

type fixture struct {
	svc   *surveillance.Service
	repo  *memRepo
	audit *auditLog
	clock *fixedClock
	net   *recordNet
}

func newFixture() fixture {
	f := fixture{
		repo:  &memRepo{self: surveillance.Hospital{ID: uuid.New(), Node: "node-03", Name: "CHU Oran", IsSelf: true}, alerts: map[uuid.UUID]surveillance.Alert{}},
		audit: &auditLog{},
		clock: &fixedClock{t: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)},
		net:   &recordNet{},
	}
	f.svc = surveillance.NewService(passTx{}, f.repo, f.audit, f.clock, newIDs{}, f.net)
	return f
}

// respiratory sets 4 influenza admissions in every window and last in window 0.
func (f fixture) respiratory(last int) {
	f.repo.counts = nil
	for w := 1; w < surveillance.SeriesLength; w++ {
		f.repo.counts = append(f.repo.counts, surveillance.WindowCount{Window: w, Code: "J11.1", Admissions: 4})
	}
	f.repo.counts = append(f.repo.counts,
		surveillance.WindowCount{Window: 0, Code: "J11.1", Admissions: last},
		surveillance.WindowCount{Window: 0, Code: "I21.4", Admissions: 50}, // not a watched syndrome
	)
}

func signedIn() context.Context {
	return domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Dr. Y. Haddad"})
}

func TestScanLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture()
	ctx := context.Background()

	f.respiratory(16)
	res, err := f.svc.Scan(ctx)
	if err != nil || res.Opened != 1 || res.Updated != 0 || res.Resolved != 0 {
		t.Fatalf("first scan: %+v, %v", res, err)
	}
	live, _ := f.repo.LiveAlertsOf(ctx, nil, f.repo.self.ID)
	if len(live) != 1 || live[0].Syndrome != surveillance.Respiratory || live[0].Observed != 16 || live[0].Severity != "high" {
		t.Fatalf("live alerts after the spike: %+v", live)
	}
	if len(f.audit.entries) != 1 || f.audit.entries[0].Action != "raised" || f.audit.entries[0].ActorID != nil {
		t.Fatalf("audit: %+v", f.audit.entries)
	}
	if len(f.net.sent) != 1 {
		t.Fatalf("network got %d alerts, want 1", len(f.net.sent))
	}

	if res, err = f.svc.Scan(ctx); err != nil || res != (surveillance.ScanResult{At: f.clock.t}) {
		t.Fatalf("unchanged rescan: %+v, %v", res, err)
	}

	f.respiratory(20)
	if res, err = f.svc.Scan(ctx); err != nil || res.Updated != 1 {
		t.Fatalf("growing outbreak: %+v, %v", res, err)
	}
	if a, _ := f.repo.Alert(ctx, nil, live[0].ID); a.PeakObserved != 20 || a.Version != 2 {
		t.Fatalf("after update: %+v", a)
	}

	f.respiratory(4)
	if res, err = f.svc.Scan(ctx); err != nil || res.Resolved != 1 {
		t.Fatalf("back to baseline: %+v, %v", res, err)
	}
	if a, _ := f.repo.Alert(ctx, nil, live[0].ID); a.Status != surveillance.StatusResolved || a.ClosedAt == nil || a.PeakObserved != 20 {
		t.Fatalf("after resolve: %+v", a)
	}
}

func TestDismissSilencesSyndrome(t *testing.T) {
	t.Parallel()
	f := newFixture()
	f.respiratory(16)
	if _, err := f.svc.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	for k := range f.repo.alerts {
		id = k
	}
	a, err := f.svc.SetStatus(signedIn(), id, nil, surveillance.StatusDismissed)
	if err != nil || a.Status != surveillance.StatusDismissed || a.ClosedAt == nil || a.Version != 2 {
		t.Fatalf("dismiss: %+v, %v", a, err)
	}
	f.clock.t = f.clock.t.Add(time.Hour)
	if res, err := f.svc.Scan(context.Background()); err != nil || res.Opened != 0 {
		t.Fatalf("scan an hour after dismissal: %+v, %v", res, err)
	}
	f.clock.t = f.clock.t.Add(24 * time.Hour)
	if res, err := f.svc.Scan(context.Background()); err != nil || res.Opened != 1 {
		t.Fatalf("scan a day after dismissal: %+v, %v", res, err)
	}
}

func TestSetStatusRules(t *testing.T) {
	t.Parallel()
	f := newFixture()
	own := surveillance.Alert{ID: uuid.New(), Hospital: f.repo.self, Syndrome: surveillance.Respiratory, Status: surveillance.StatusOpen, Version: 3}
	replica := surveillance.Alert{ID: uuid.New(), Hospital: surveillance.Hospital{ID: uuid.New(), Node: "node-05"}, Syndrome: surveillance.Rash, Status: surveillance.StatusOpen, Version: 1}
	f.repo.alerts[own.ID], f.repo.alerts[replica.ID] = own, replica
	stale, current := 2, 3

	cases := []struct {
		name    string
		ctx     context.Context
		id      uuid.UUID
		version *int
		status  string
		want    error
	}{
		{"needs a signed-in member", context.Background(), own.ID, nil, surveillance.StatusAcknowledged, domain.ErrUnauthenticated},
		{"unknown status", signedIn(), own.ID, nil, "resolved", domain.ErrValidation},
		{"unknown alert", signedIn(), uuid.New(), nil, surveillance.StatusAcknowledged, domain.ErrNotFound},
		{"stale version", signedIn(), own.ID, &stale, surveillance.StatusAcknowledged, domain.ErrConflict},
		{"another hospital's alert is read-only", signedIn(), replica.ID, nil, surveillance.StatusDismissed, domain.ErrNotAllowed},
	}
	for _, c := range cases {
		if _, err := f.svc.SetStatus(c.ctx, c.id, c.version, c.status); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", c.name, err, c.want)
		}
	}

	a, err := f.svc.SetStatus(signedIn(), own.ID, &current, surveillance.StatusAcknowledged)
	if err != nil || a.Status != surveillance.StatusAcknowledged || a.AcknowledgedBy == nil || a.Version != 4 {
		t.Fatalf("acknowledge: %+v, %v", a, err)
	}
	if _, err := f.svc.SetStatus(signedIn(), own.ID, nil, surveillance.StatusAcknowledged); !errors.Is(err, domain.ErrNotAllowed) {
		t.Fatalf("acknowledge twice: %v", err)
	}
	if got := f.audit.entries[len(f.audit.entries)-1]; got.Action != "acknowledged" || got.ActorID == nil {
		t.Fatalf("audit: %+v", got)
	}
}

func TestSignals(t *testing.T) {
	t.Parallel()
	f := newFixture()
	f.respiratory(16)
	if _, err := f.svc.Signals(context.Background()); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("signals without a member: %v", err)
	}
	sigs, err := f.svc.Signals(signedIn())
	if err != nil || len(sigs) != len(surveillance.Syndromes) {
		t.Fatalf("signals: %d, %v", len(sigs), err)
	}
	resp := sigs[0]
	if resp.Syndrome != surveillance.Respiratory || resp.Latest.Level != surveillance.LevelAlert || len(resp.Points) != surveillance.SeriesLength {
		t.Fatalf("respiratory: %+v", resp.Latest)
	}
	if resp.Points[0].Expected != nil || resp.Points[len(resp.Points)-1].Expected == nil {
		t.Fatal("the band starts once a baseline exists")
	}
	if !resp.Points[len(resp.Points)-1].End.Equal(f.clock.t) || resp.Points[len(resp.Points)-1].Admissions != 16 {
		t.Fatalf("last point: %+v", resp.Points[len(resp.Points)-1])
	}
	if sigs[1].Latest.Level != surveillance.LevelNormal {
		t.Fatalf("gastrointestinal with no admissions: %+v", sigs[1].Latest)
	}
}
