package resources_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var (
	now   = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	self  = uuid.New()
	oran  = uuid.New()
	actor = domain.Actor{StaffID: uuid.New(), Name: "Dr. Yacine Haddad"}
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return now }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

// world is every fake at once: repo, tx runner, auditor, outbox, publisher, notifier.
type world struct {
	res      map[uuid.UUID]resources.Resource
	loans    map[uuid.UUID]resources.Loan
	share    bool
	audits   []domain.AuditEntry
	outbox   []domain.OutboxEvent
	events   []domain.Event
	notices  []domain.Notice
	recounts int
	codes    map[string]bool
}

func newWorld() *world {
	return &world{res: map[uuid.UUID]resources.Resource{}, loans: map[uuid.UUID]resources.Loan{}, codes: map[string]bool{}}
}

func (w *world) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, "tx")
}
func (w *world) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	w.audits = append(w.audits, e)
	return nil
}
func (w *world) Enqueue(_ context.Context, _ domain.Tx, e domain.OutboxEvent) error {
	w.outbox = append(w.outbox, e)
	return nil
}
func (w *world) Publish(_ context.Context, _ domain.Tx, e domain.Event) error {
	w.events = append(w.events, e)
	return nil
}
func (w *world) Notify(_ context.Context, _ domain.Tx, n domain.Notice) error {
	w.notices = append(w.notices, n)
	return nil
}
func (w *world) DepartmentExists(_ context.Context, _ domain.Tx, id string) (bool, error) {
	return id == "cardiology", nil
}
func (w *world) NodeSettings(context.Context, domain.Tx) (platform.NodeSettings, error) {
	return platform.NodeSettings{Node: "node-03", ShareByDefault: w.share}, nil
}
func (w *world) Peer(_ context.Context, _ domain.Tx, id uuid.UUID) (platform.Hospital, error) {
	switch id {
	case self:
		return platform.Hospital{ID: self, Name: "CHU Alger", IsSelf: true}, nil
	case oran:
		return platform.Hospital{ID: oran, Name: "CHU Oran"}, nil
	}
	return platform.Hospital{}, domain.ErrNotFound
}
func (w *world) ListResources(context.Context, domain.Tx, string) ([]resources.Resource, error) {
	return nil, nil
}
func (w *world) ResourceKPIs(context.Context, domain.Tx, string) (resources.KPIs, error) {
	return resources.KPIs{}, nil
}
func (w *world) ResourceForUpdate(_ context.Context, _ domain.Tx, id uuid.UUID) (resources.Resource, error) {
	r, ok := w.res[id]
	if !ok {
		return r, domain.ErrNotFound
	}
	return r, nil
}
func (w *world) SelfPeerID(context.Context, domain.Tx) (uuid.UUID, error) { return self, nil }
func (w *world) ResourceCodeTaken(_ context.Context, _ domain.Tx, _ uuid.UUID, code string) (bool, error) {
	return w.codes[code], nil
}
func (w *world) InsertResource(_ context.Context, _ domain.Tx, r resources.Resource, _ time.Time) error {
	w.res[r.ID], w.codes[r.Code] = r, true
	return nil
}
func (w *world) SaveResource(_ context.Context, _ domain.Tx, r resources.Resource, _ time.Time) (int, error) {
	if w.res[r.ID].Version != r.Version {
		return 0, domain.ErrConflict
	}
	r.Version++
	w.res[r.ID] = r
	return r.Version, nil
}
func (w *world) RecountSelfCapacity(context.Context, domain.Tx, time.Time) error {
	w.recounts++
	return nil
}
func (w *world) InsertLoan(_ context.Context, _ domain.Tx, l resources.Loan) error {
	w.loans[l.ID] = l
	return nil
}
func (w *world) LoanForUpdate(_ context.Context, _ domain.Tx, id uuid.UUID) (resources.Loan, error) {
	l, ok := w.loans[id]
	if !ok {
		return l, domain.ErrNotFound
	}
	return l, nil
}
func (w *world) CloseLoan(_ context.Context, _ domain.Tx, id uuid.UUID, at time.Time) error {
	l := w.loans[id]
	l.ReturnedAt = &at
	w.loans[id] = l
	return nil
}

func (w *world) service() *resources.Service {
	return resources.NewService(resources.Deps{
		Tx: w, Repo: w, Audit: w, Outbox: w, Publish: w, Notifier: w, Clock: fixedClock{}, IDs: newIDs{},
	})
}

func (w *world) add(r resources.Resource) resources.Resource {
	r.ID, r.Version, r.DepartmentID = uuid.New(), 1, "cardiology"
	w.res[r.ID] = r
	return r
}

func ptr[T any](v T) *T { return &v }

var signedIn = domain.WithActor(context.Background(), actor)

func TestLevel(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		r     resources.Resource
		level int
		label string
	}{
		{"blood under threshold", resources.Resource{Type: "blood", Quantity: ptr(8), Threshold: ptr(10)}, 32, "8 units"},
		{"blood capped at 100", resources.Resource{Type: "blood", Quantity: ptr(31), Threshold: ptr(12)}, 100, "31 units"},
		{"pharmacy doses", resources.Resource{Type: "pharmacy", Quantity: ptr(36), Threshold: ptr(40)}, 36, "36 doses"},
		{"no threshold yet", resources.Resource{Type: "pharmacy", Quantity: ptr(5)}, 60, "5 doses"},
		{"bed in use", resources.Resource{Type: "bed", Status: "in-use"}, 100, "Occupied"},
		{"bed reserved", resources.Resource{Type: "bed", Status: "reserved"}, 20, "Held"},
		{"bed free", resources.Resource{Type: "bed", Status: "available"}, 20, "Free"},
		{"ventilator on loan", resources.Resource{Type: "equipment", Status: "on-loan"}, 100, "On loan"},
		{"defibrillator ready", resources.Resource{Type: "equipment", Status: "ready"}, 100, "Ready"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if l, s := c.r.Level(); l != c.level || s != c.label {
				t.Errorf("Level() = %d %q, want %d %q", l, s, c.level, c.label)
			}
		})
	}
}

// O− at 12 units, threshold 10: 8 makes it low and raises one alert; 7 raises none.
func TestUpdateQuantityCrossingThresholdAlertsOnce(t *testing.T) {
	t.Parallel()
	w := newWorld()
	r := w.add(resources.Resource{Name: "O− packed red cells", Type: "blood", Status: "available", Quantity: ptr(12), Threshold: ptr(10)})
	svc := w.service()

	got, err := svc.Update(signedIn, r.ID, ptr(1), resources.Patch{Quantity: ptr(8)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "low" || got.Version != 2 {
		t.Errorf("status %s version %d, want low 2", got.Status, got.Version)
	}
	if l, _ := got.Level(); l != 32 {
		t.Errorf("level %d, want 32", l)
	}
	if len(w.notices) != 1 || w.notices[0].Kind != domain.NoticeAlert || w.notices[0].Title != "O− packed red cells below safety stock" || w.notices[0].StaffID != nil {
		t.Fatalf("notices = %+v, want one node-wide alert", w.notices)
	}
	if _, err := svc.Update(signedIn, r.ID, nil, resources.Patch{Quantity: ptr(7)}); err != nil {
		t.Fatal(err)
	}
	if len(w.notices) != 1 {
		t.Errorf("second update raised %d notices, want still 1", len(w.notices))
	}
	if _, err := svc.Update(signedIn, r.ID, nil, resources.Patch{Quantity: ptr(15)}); err != nil {
		t.Fatal(err)
	}
	if w.res[r.ID].Status != "available" {
		t.Errorf("back over threshold: status %s, want available", w.res[r.ID].Status)
	}
	if len(w.audits) != 3 || len(w.events) != 3 || w.events[0].Name != domain.EventResource {
		t.Errorf("audits %d events %v, want 3 each", len(w.audits), w.events)
	}
}

func TestUpdateErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		version *int
		patch   resources.Patch
		unknown bool
		want    error
	}{
		{"stale If-Match", ptr(7), resources.Patch{Sub: ptr("x")}, false, domain.ErrConflict},
		{"unknown resource", nil, resources.Patch{Sub: ptr("x")}, true, domain.ErrNotFound},
		{"bad status", nil, resources.Patch{Status: ptr("broken")}, false, domain.ErrValidation},
		{"on-loan only through a loan", nil, resources.Patch{Status: ptr("on-loan")}, false, domain.ErrValidation},
		{"negative quantity", nil, resources.Patch{Quantity: ptr(-1)}, false, domain.ErrValidation},
		{"quantity on a bed", nil, resources.Patch{Quantity: ptr(3)}, false, domain.ErrValidation},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld()
			r := w.add(resources.Resource{Name: "Bed 01", Type: "bed", Status: "available"})
			id := r.ID
			if c.unknown {
				id = uuid.New()
			}
			if _, err := w.service().Update(signedIn, id, c.version, c.patch); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
	if _, err := newWorld().service().Update(context.Background(), uuid.New(), nil, resources.Patch{}); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Errorf("no actor: err = %v", err)
	}
}

func TestSetSharedWritesOutboxAuditAndCapacity(t *testing.T) {
	t.Parallel()
	w := newWorld()
	r := w.add(resources.Resource{Name: "Bed 03", Type: "bed", Status: "available"})
	svc := w.service()
	got, err := svc.SetShared(signedIn, r.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Shared || len(w.outbox) != 1 || w.outbox[0].Type != "resource.shared_changed" || w.outbox[0].AggregateID != r.ID {
		t.Fatalf("shared %t outbox %+v", got.Shared, w.outbox)
	}
	if len(w.audits) != 1 || w.audits[0].Action != "offered to the network" || w.recounts != 1 {
		t.Errorf("audits %+v recounts %d", w.audits, w.recounts)
	}
	// Same value again: nothing written.
	if _, err := svc.SetShared(signedIn, r.ID, true); err != nil {
		t.Fatal(err)
	}
	if len(w.outbox) != 1 || len(w.audits) != 1 {
		t.Errorf("no-op wrote outbox %d audits %d", len(w.outbox), len(w.audits))
	}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.share = true
	svc := w.service()
	bed, err := svc.Create(signedIn, resources.NewResource{Name: "Bed 40", Type: "bed", Location: "Cardio B", DepartmentID: "cardiology"})
	if err != nil {
		t.Fatal(err)
	}
	if !bed.Shared || len(bed.Code) != 8 || bed.Code[:4] != "BED-" || bed.Status != "available" || bed.Sub != "Added on node-03" {
		t.Errorf("bed = %+v, want shared by default and a BED-#### code", bed)
	}
	blood, err := svc.Create(signedIn, resources.NewResource{Name: "B− packed red cells", Type: "blood", Location: "Blood bank", DepartmentID: "cardiology", Quantity: ptr(4)})
	if err != nil {
		t.Fatal(err)
	}
	if blood.Shared || blood.Code[:4] != "BLO-" {
		t.Errorf("blood = %+v, want not shared, BLO- code", blood)
	}
	errs := []struct {
		name string
		in   resources.NewResource
		want error
	}{
		{"missing name", resources.NewResource{Type: "bed", Location: "x", DepartmentID: "cardiology"}, domain.ErrValidation},
		{"bad type", resources.NewResource{Name: "x", Type: "car", Location: "x", DepartmentID: "cardiology"}, domain.ErrValidation},
		{"blood without quantity", resources.NewResource{Name: "x", Type: "blood", Location: "x", DepartmentID: "cardiology"}, domain.ErrValidation},
		{"unknown department", resources.NewResource{Name: "x", Type: "bed", Location: "x", DepartmentID: "mars"}, domain.ErrNotFound},
	}
	for _, c := range errs {
		if _, err := svc.Create(signedIn, c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestLendAndReturnVentilator(t *testing.T) {
	t.Parallel()
	w := newWorld()
	v := w.add(resources.Resource{Name: "Ventilator · Hamilton C3", Type: "equipment", Status: "available"})
	svc := w.service()
	l, err := svc.Lend(signedIn, v.ID, resources.NewLoan{HospitalID: oran, Quantity: 1, DueAt: now.Add(48 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if w.res[v.ID].Status != "on-loan" || l.HospitalID != oran {
		t.Fatalf("status %s loan %+v", w.res[v.ID].Status, l)
	}
	if _, err := svc.Lend(signedIn, v.ID, resources.NewLoan{HospitalID: oran, Quantity: 1, DueAt: now.Add(time.Hour)}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("lend twice: err = %v, want conflict", err)
	}
	back, err := svc.Return(signedIn, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if back.ReturnedAt == nil || w.res[v.ID].Status != "available" {
		t.Errorf("returned %v status %s", back.ReturnedAt, w.res[v.ID].Status)
	}
	if _, err := svc.Return(signedIn, l.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("return twice: err = %v, want conflict", err)
	}
	if _, err := svc.Return(signedIn, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown loan: err = %v, want not found", err)
	}
}

func TestLendQuantity(t *testing.T) {
	t.Parallel()
	w := newWorld()
	o := w.add(resources.Resource{Name: "O− packed red cells", Type: "blood", Status: "available", Quantity: ptr(12), Threshold: ptr(10)})
	svc := w.service()
	l, err := svc.Lend(signedIn, o.ID, resources.NewLoan{HospitalID: oran, Quantity: 4, DueAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if r := w.res[o.ID]; *r.Quantity != 8 || r.Status != "low" || len(w.notices) != 1 {
		t.Errorf("after lending 4: quantity %d status %s notices %d", *r.Quantity, r.Status, len(w.notices))
	}
	if _, err := svc.Return(signedIn, l.ID); err != nil {
		t.Fatal(err)
	}
	if r := w.res[o.ID]; *r.Quantity != 12 || r.Status != "available" {
		t.Errorf("after return: quantity %d status %s", *r.Quantity, r.Status)
	}
	errs := []struct {
		name string
		in   resources.NewLoan
		want error
	}{
		{"more than in stock", resources.NewLoan{HospitalID: oran, Quantity: 40, DueAt: now.Add(time.Hour)}, domain.ErrConflict},
		{"to this node", resources.NewLoan{HospitalID: self, Quantity: 1, DueAt: now.Add(time.Hour)}, domain.ErrValidation},
		{"unknown hospital", resources.NewLoan{HospitalID: uuid.New(), Quantity: 1, DueAt: now.Add(time.Hour)}, domain.ErrNotFound},
		{"due in the past", resources.NewLoan{HospitalID: oran, Quantity: 1, DueAt: now.Add(-time.Hour)}, domain.ErrValidation},
		{"zero quantity", resources.NewLoan{HospitalID: oran, Quantity: 0, DueAt: now.Add(time.Hour)}, domain.ErrValidation},
	}
	for _, c := range errs {
		if _, err := svc.Lend(signedIn, o.ID, c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

// A lent device changes status only through its return; a shared resource
// keeps the published capacity current.
func TestUpdateOnLoanAndSharedCapacity(t *testing.T) {
	t.Parallel()
	w := newWorld()
	v := w.add(resources.Resource{Name: "Ventilator · Hamilton C3", Type: "equipment", Status: "on-loan"})
	if _, err := w.service().Update(signedIn, v.ID, nil, resources.Patch{Status: ptr("available")}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("status change on loan: err = %v, want conflict", err)
	}
	o := w.add(resources.Resource{Name: "O+ packed red cells", Type: "blood", Status: "available", Quantity: ptr(31), Threshold: ptr(12), Shared: true})
	if _, err := w.service().Update(signedIn, o.ID, nil, resources.Patch{Quantity: ptr(20)}); err != nil {
		t.Fatal(err)
	}
	if w.recounts != 1 {
		t.Errorf("recounts %d after changing a shared resource, want 1", w.recounts)
	}
}
