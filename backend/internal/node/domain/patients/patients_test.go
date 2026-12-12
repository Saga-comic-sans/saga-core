package patients_test

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type fakeRepo struct {
	patients.Repo
	signRace bool
	self     patients.Peer
	peers    map[uuid.UUID]patients.Peer
	staff    []patients.Person
	depts    map[string]patients.Department
	cols     map[string][]patients.Column
	pats     map[uuid.UUID]patients.Patient
	versions map[uuid.UUID][]patients.Version
	events   []patients.Event
	comments map[uuid.UUID]patients.Comment
	meds     map[uuid.UUID]patients.Medication
	stopped  map[uuid.UUID]bool
	vitals   []patients.Vital
	shares   map[uuid.UUID]patients.Share
	notes    []patients.Notification
	outbox   []patients.OutboxEvent
}

func newFakeRepo() *fakeRepo {
	self := patients.Peer{ID: uuid.New(), Node: "node-03", Name: "CHU Alger", IsSelf: true}
	oran := patients.Peer{ID: uuid.New(), Node: "node-07", Name: "CHU Oran"}
	return &fakeRepo{
		self: self, peers: map[uuid.UUID]patients.Peer{self.ID: self, oran.ID: oran},
		depts: map[string]patients.Department{"cardiology": {ID: "cardiology", Name: "Cardiology", Head: "Dr. Yacine Haddad"}},
		cols: map[string][]patients.Column{"cardiology": {
			{Key: "mrn", Label: "MRN", Type: "text", BuiltIn: true},
			{Key: "cnas", Label: "CNAS no.", Type: "number", Share: true, Position: 1},
			{Key: "note", Label: "Note", Type: "text", Position: 2},
		}},
		pats: map[uuid.UUID]patients.Patient{}, versions: map[uuid.UUID][]patients.Version{}, comments: map[uuid.UUID]patients.Comment{},
		meds: map[uuid.UUID]patients.Medication{}, stopped: map[uuid.UUID]bool{}, shares: map[uuid.UUID]patients.Share{},
	}
}

func (f *fakeRepo) Department(_ context.Context, _ domain.Tx, id string) (patients.Department, error) {
	if d, ok := f.depts[id]; ok {
		return d, nil
	}
	return patients.Department{}, domain.ErrNotFound
}
func (f *fakeRepo) Self(context.Context, domain.Tx) (patients.Peer, error) { return f.self, nil }
func (f *fakeRepo) Hospital(_ context.Context, _ domain.Tx, id uuid.UUID) (patients.Peer, error) {
	if p, ok := f.peers[id]; ok {
		return p, nil
	}
	return patients.Peer{}, domain.ErrNotFound
}
func (f *fakeRepo) StaffDirectory(context.Context, domain.Tx) ([]patients.Person, error) {
	return f.staff, nil
}
func (f *fakeRepo) Columns(_ context.Context, _ domain.Tx, dept string) ([]patients.Column, error) {
	return f.cols[dept], nil
}
func (f *fakeRepo) Column(_ context.Context, _ domain.Tx, dept, key string) (patients.Column, error) {
	for _, c := range f.cols[dept] {
		if c.Key == key {
			return c, nil
		}
	}
	return patients.Column{}, domain.ErrNotFound
}
func (f *fakeRepo) ColumnKeyTaken(ctx context.Context, tx domain.Tx, dept, key string) (bool, error) {
	_, err := f.Column(ctx, tx, dept, key)
	return err == nil, nil
}
func (f *fakeRepo) NextColumnPosition(_ context.Context, _ domain.Tx, dept string) (int, error) {
	return len(f.cols[dept]), nil
}
func (f *fakeRepo) InsertColumn(_ context.Context, _ domain.Tx, dept string, c patients.Column, _ time.Time) error {
	f.cols[dept] = append(f.cols[dept], c)
	return nil
}
func (f *fakeRepo) UpdateColumn(_ context.Context, _ domain.Tx, dept string, c patients.Column) error {
	for i := range f.cols[dept] {
		if f.cols[dept][i].Key == c.Key {
			f.cols[dept][i] = c
		}
	}
	return nil
}
func (f *fakeRepo) DeleteColumn(_ context.Context, _ domain.Tx, dept, key string) error {
	f.cols[dept] = slices.DeleteFunc(f.cols[dept], func(c patients.Column) bool { return c.Key == key })
	return nil
}
func (f *fakeRepo) AddCustomKey(context.Context, domain.Tx, string, string) error { return nil }
func (f *fakeRepo) LockMRN(context.Context, domain.Tx) error                      { return nil }
func (f *fakeRepo) NextMRNNumber(_ context.Context, _ domain.Tx, prefix string) (int, error) {
	n := 8000
	for _, p := range f.pats {
		var x int
		if strings.HasPrefix(p.MRN, prefix+"-") {
			for _, c := range strings.TrimPrefix(p.MRN, prefix+"-") {
				x = x*10 + int(c-'0')
			}
			n = max(n, x+1)
		}
	}
	return n, nil
}
func (f *fakeRepo) InsertPatient(_ context.Context, _ domain.Tx, p patients.Patient, _ time.Time) error {
	f.pats[p.ID] = p
	return nil
}
func (f *fakeRepo) Patient(_ context.Context, _ domain.Tx, id uuid.UUID) (patients.Patient, error) {
	if p, ok := f.pats[id]; ok {
		return p, nil
	}
	return patients.Patient{}, domain.ErrNotFound
}
func (f *fakeRepo) PatientForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (patients.Patient, error) {
	return f.Patient(ctx, tx, id)
}
func (f *fakeRepo) UpdatePatient(_ context.Context, _ domain.Tx, p patients.Patient, version int, _ time.Time) (bool, error) {
	if f.pats[p.ID].Version != version {
		return false, nil
	}
	p.Version++
	f.pats[p.ID] = p
	return true, nil
}
func (f *fakeRepo) TouchPatient(context.Context, domain.Tx, uuid.UUID, time.Time) error { return nil }
func (f *fakeRepo) ActiveShares(_ context.Context, _ domain.Tx, ids []uuid.UUID, now time.Time) ([]patients.Share, error) {
	var out []patients.Share
	for _, s := range f.shares {
		if slices.Contains(ids, s.PatientID) && s.RevokedAt == nil && s.ExpiresAt.After(now) {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeRepo) Versions(_ context.Context, _ domain.Tx, pid uuid.UUID) ([]patients.Version, error) {
	vs := slices.Clone(f.versions[pid])
	sort.Slice(vs, func(i, j int) bool { return vs[i].Number > vs[j].Number })
	return vs, nil
}
func (f *fakeRepo) LiveVersion(ctx context.Context, tx domain.Tx, pid uuid.UUID) (patients.Version, error) {
	vs, _ := f.Versions(ctx, tx, pid)
	if len(vs) == 0 {
		return patients.Version{}, domain.ErrNotFound
	}
	return vs[0], nil
}
func (f *fakeRepo) Version(_ context.Context, _ domain.Tx, id, pid uuid.UUID) (patients.Version, error) {
	for _, v := range f.versions[pid] {
		if v.ID == id {
			return v, nil
		}
	}
	return patients.Version{}, domain.ErrNotFound
}
func (f *fakeRepo) InsertVersion(_ context.Context, _ domain.Tx, p patients.Patient, v patients.Version) error {
	f.versions[p.ID] = append(f.versions[p.ID], v)
	return nil
}
func (f *fakeRepo) SignVersion(_ context.Context, _ domain.Tx, v patients.Version, by uuid.UUID, at time.Time) (bool, error) {
	for pid, vs := range f.versions {
		for i := range vs {
			if vs[i].ID == v.ID {
				if f.signRace {
					f.versions[pid][i].RowVersion++
				}
				if vs[i].RowVersion != v.RowVersion {
					return false, nil
				}
				f.versions[pid][i].SignedByID, f.versions[pid][i].SignedAt = &by, &at
				f.versions[pid][i].RowVersion++
			}
		}
	}
	return true, nil
}
func (f *fakeRepo) Events(context.Context, domain.Tx, uuid.UUID) ([]patients.Event, error) {
	return f.events, nil
}
func (f *fakeRepo) InsertEvent(_ context.Context, _ domain.Tx, _ uuid.UUID, e patients.Event) error {
	f.events = append(f.events, e)
	return nil
}
func (f *fakeRepo) Comments(context.Context, domain.Tx, uuid.UUID) ([]patients.Comment, error) {
	return nil, nil
}
func (f *fakeRepo) Comment(_ context.Context, _ domain.Tx, id, _ uuid.UUID) (patients.Comment, error) {
	if c, ok := f.comments[id]; ok {
		return c, nil
	}
	return patients.Comment{}, domain.ErrNotFound
}
func (f *fakeRepo) InsertComment(_ context.Context, _ domain.Tx, _ uuid.UUID, c patients.Comment) error {
	f.comments[c.ID] = c
	return nil
}
func (f *fakeRepo) LatestVitals(context.Context, domain.Tx, uuid.UUID) ([]patients.Vital, error) {
	return nil, nil
}
func (f *fakeRepo) InsertVital(_ context.Context, _ domain.Tx, _, _ uuid.UUID, v patients.Vital) error {
	f.vitals = append(f.vitals, v)
	return nil
}
func (f *fakeRepo) ActiveMedications(context.Context, domain.Tx, uuid.UUID) ([]patients.Medication, error) {
	return nil, nil
}
func (f *fakeRepo) ActiveMedicationByName(_ context.Context, _ domain.Tx, _ uuid.UUID, name string) (patients.Medication, error) {
	for id, m := range f.meds {
		if !f.stopped[id] && strings.EqualFold(m.Name, name) {
			return m, nil
		}
	}
	return patients.Medication{}, domain.ErrNotFound
}
func (f *fakeRepo) StopMedication(_ context.Context, _ domain.Tx, id uuid.UUID, _ time.Time) error {
	f.stopped[id] = true
	return nil
}
func (f *fakeRepo) InsertMedication(_ context.Context, _ domain.Tx, _ uuid.UUID, m patients.Medication) error {
	f.meds[m.ID] = m
	return nil
}
func (f *fakeRepo) InsertShare(_ context.Context, _ domain.Tx, s patients.Share) error {
	f.shares[s.ID] = s
	return nil
}

func (f *fakeRepo) Notify(_ context.Context, _ domain.Tx, n domain.Notice) error {
	f.notes = append(f.notes, patients.Notification{StaffID: n.StaffID, Kind: n.Kind, Title: n.Title, Body: n.Body, Href: n.Href})
	return nil
}
func (f *fakeRepo) InsertOutbox(_ context.Context, _ domain.Tx, e patients.OutboxEvent) error {
	f.outbox = append(f.outbox, e)
	return nil
}

type fakeTx struct{ audit, pending []domain.AuditEntry }

func (t *fakeTx) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	t.pending = nil
	if err := fn(ctx, t); err != nil {
		return err
	}
	t.audit = append(t.audit, t.pending...)
	return nil
}

func (t *fakeTx) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	t.pending = append(t.pending, e)
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

type fixture struct {
	svc         *patients.Service
	repo        *fakeRepo
	tx          *fakeTx
	now         time.Time
	head, nurse domain.Actor
}

func newFixture() fixture {
	repo, tx := newFakeRepo(), &fakeTx{}
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	head := domain.Actor{StaffID: uuid.New(), Name: "Dr. Yacine Haddad"}
	nurse := domain.Actor{StaffID: uuid.New(), Name: "Rania Djebbar"}
	repo.staff = []patients.Person{{ID: head.StaffID, Name: head.Name}, {ID: nurse.StaffID, Name: nurse.Name}}
	svc := patients.NewService(tx, repo, tx, fixedClock{now}, newIDs{}, nil, repo)
	return fixture{svc: svc, repo: repo, tx: tx, now: now, head: head, nurse: nurse}
}

func as(a domain.Actor) context.Context { return domain.WithActor(context.Background(), a) }

func newPatient() patients.NewPatient {
	return patients.NewPatient{FirstName: "Nadia", LastName: "Ferhat", Sex: "F", DOB: "1990-05-24", Ward: "Cardio A", DepartmentID: "cardiology", Reason: "chest pain"}
}

func fields(err error) map[string]string {
	var v *domain.ValidationError
	if errors.As(err, &v) {
		return v.Fields
	}
	return nil
}

func TestAdmit(t *testing.T) {
	t.Parallel()
	f := newFixture()
	ctx := as(f.nurse)

	r, err := f.svc.Admit(ctx, newPatient())
	if err != nil {
		t.Fatal(err)
	}
	if r.MRN != "0003-8000" || r.Status != "admitted" || r.Live.Number != 1 || r.Live.Summary != "Admission note" {
		t.Fatalf("admitted %+v live %+v", r.Patient, r.Live)
	}
	if !strings.HasPrefix(r.Live.HTML, "<h3>Admission note</h3><p>Admitted to Cardio A for chest pain.") {
		t.Fatalf("admission note = %q", r.Live.HTML)
	}
	if _, ok := r.Custom["note"]; !ok {
		t.Fatal("custom columns start as null")
	}
	r2, _ := f.svc.Admit(ctx, newPatient())
	if r2.MRN != "0003-8001" || len(f.tx.audit) != 2 || f.tx.audit[0].Action != "admitted" {
		t.Fatalf("second MRN %s, audit %+v", r2.MRN, f.tx.audit)
	}

	cases := []struct {
		name  string
		edit  func(*patients.NewPatient)
		field string
	}{
		{"no first name", func(p *patients.NewPatient) { p.FirstName = " " }, "firstName"},
		{"bad sex", func(p *patients.NewPatient) { p.Sex = "X" }, "sex"},
		{"bad dob", func(p *patients.NewPatient) { p.DOB = "24/05/1990" }, "dob"},
		{"future dob", func(p *patients.NewPatient) { p.DOB = "2027-01-01" }, "dob"},
		{"unknown department", func(p *patients.NewPatient) { p.DepartmentID = "mars" }, "departmentId"},
		{"unknown attending", func(p *patients.NewPatient) { p.AttendingID = uuid.New().String() }, "attendingId"},
	}
	for _, c := range cases {
		p := newPatient()
		c.edit(&p)
		if _, err := f.svc.Admit(ctx, p); fields(err)[c.field] == "" {
			t.Errorf("%s: %v, want a validation error on %s", c.name, err, c.field)
		}
	}
}

func TestClosedDepartmentTakesNoPatients(t *testing.T) {
	t.Parallel()
	f := newFixture()
	f.repo.depts["icu"] = patients.Department{ID: "icu", Name: "Intensive care", Closed: true}
	p := newPatient()
	p.DepartmentID = "icu"
	if _, err := f.svc.Admit(as(f.nurse), p); fields(err)["departmentId"] == "" {
		t.Fatalf("admit to a closed department = %v, want a departmentId field error", err)
	}
	if _, err := f.svc.Import(as(f.nurse), []patients.NewPatient{newPatient(), p}); fields(err)["rows.1.departmentId"] == "" {
		t.Fatalf("import into a closed department = %v, want rows.1.departmentId", err)
	}
	if _, err := f.svc.Admit(as(f.nurse), newPatient()); err != nil {
		t.Fatalf("an open department still admits: %v", err)
	}
}

func TestMovePatient(t *testing.T) {
	t.Parallel()
	f := newFixture()
	f.repo.depts["icu"] = patients.Department{ID: "icu", Name: "Intensive care"}
	f.repo.depts["surgery"] = patients.Department{ID: "surgery", Name: "Surgery", Closed: true}
	r, err := f.svc.Admit(as(f.nurse), newPatient())
	if err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }
	cases := []struct {
		name  string
		patch patients.PatientPatch
		field string
	}{
		{"unknown department", patients.PatientPatch{DepartmentID: str("mars"), Ward: str("A")}, "departmentId"},
		{"closed department", patients.PatientPatch{DepartmentID: str("surgery"), Ward: str("A")}, "departmentId"},
		{"no ward", patients.PatientPatch{DepartmentID: str("icu")}, "ward"},
	}
	for _, c := range cases {
		if _, err := f.svc.Update(as(f.nurse), r.ID, nil, c.patch); fields(err)[c.field] == "" {
			t.Errorf("%s: %v, want a validation error on %s", c.name, err, c.field)
		}
	}
	moved, err := f.svc.Update(as(f.nurse), r.ID, nil, patients.PatientPatch{DepartmentID: str("icu"), Ward: str("ICU · bay 2")})
	if err != nil || moved.DepartmentID != "icu" || moved.Ward != "ICU · bay 2" || moved.Bed != nil {
		t.Fatalf("move = dept %q ward %q bed %v, %v", moved.DepartmentID, moved.Ward, moved.Bed, err)
	}
}

func TestRequiredCustomColumn(t *testing.T) {
	t.Parallel()
	f := newFixture()
	cnas, yes := "cnas", true
	if _, err := f.svc.UpdateColumn(as(f.head), "cardiology", cnas, patients.ColumnPatch{Required: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Admit(as(f.nurse), newPatient()); fields(err)["custom.cnas"] == "" {
		t.Fatalf("missing CNAS: %v, want custom.cnas", err)
	}
	p := newPatient()
	p.CNAS = "16 8204 1132 47"
	if _, err := f.svc.Admit(as(f.nurse), p); err != nil {
		t.Fatalf("with CNAS: %v", err)
	}
}

func TestImport(t *testing.T) {
	t.Parallel()
	f := newFixture()
	rows := make([]patients.NewPatient, 10)
	for i := range rows {
		rows[i] = newPatient()
	}
	rows[6].Sex = ""
	_, err := f.svc.Import(as(f.nurse), rows)
	if fs := fields(err); len(fs) != 1 || fs["rows.6.sex"] == "" {
		t.Fatalf("bad row: %v %v, want rows.6.sex only", err, fs)
	}
	if len(f.repo.pats) != 0 {
		t.Fatal("a bad row must create nothing")
	}
	rows[6].Sex = "M"
	out, err := f.svc.Import(as(f.nurse), rows)
	if err != nil || len(out) != 10 || len(f.repo.pats) != 10 || out[9].MRN != "0003-8009" {
		t.Fatalf("fixed import: %v, %d patients", err, len(f.repo.pats))
	}
	if len(f.tx.audit) != 1 {
		t.Fatalf("an import is one audit row, got %d", len(f.tx.audit))
	}
	if _, err := f.svc.Import(as(f.nurse), make([]patients.NewPatient, 501)); fields(err)["rows"] == "" {
		t.Fatalf("501 rows: %v", err)
	}
}

func TestUpdateVersion(t *testing.T) {
	t.Parallel()
	f := newFixture()
	r, _ := f.svc.Admit(as(f.nurse), newPatient())
	ward, stale := "Cardio B", 7
	if _, err := f.svc.Update(as(f.nurse), r.ID, &stale, patients.PatientPatch{Ward: &ward}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale If-Match: %v", err)
	}
	cur := r.Version
	got, err := f.svc.Update(as(f.nurse), r.ID, &cur, patients.PatientPatch{Ward: &ward, Custom: map[string]any{"note": "x"}})
	if err != nil || got.Ward != "Cardio B" || got.Version != cur+1 || got.Custom["note"] != "x" {
		t.Fatalf("update: %v %+v", err, got.Patient)
	}
	if _, ok := got.Custom["cnas"]; !ok {
		t.Fatal("custom must be merged, not replaced")
	}
}

func TestSignRecordLostRace(t *testing.T) {
	t.Parallel()
	f := newFixture()
	r, _ := f.svc.Admit(as(f.head), newPatient())
	f.repo.signRace = true
	if _, err := f.svc.SignRecord(as(f.head), r.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("sign after a concurrent change: %v, want conflict", err)
	}
	f.repo.signRace = false
	if _, err := f.svc.SignRecord(as(f.head), r.ID); err != nil {
		t.Fatalf("sign again with the fresh version: %v", err)
	}
}

func TestRecordVersions(t *testing.T) {
	t.Parallel()
	f := newFixture()
	r, _ := f.svc.Admit(as(f.head), newPatient())
	ctx := as(f.head)

	saved, err := f.svc.SaveRecord(ctx, r.ID, 1, `<p onclick="x">ok</p><script>alert(1)</script>`)
	if err != nil || saved.Version != 2 {
		t.Fatalf("save from v1: %v %+v", err, saved)
	}
	if live, _ := f.repo.LiveVersion(ctx, nil, r.ID); live.HTML != "<p>ok</p>" {
		t.Fatalf("stored html %q is not sanitised", live.HTML)
	}
	if _, err := f.svc.SaveRecord(as(f.nurse), r.ID, 1, "<p>late</p>"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second save from v1: %v, want conflict", err)
	}
	if _, err := f.svc.SignRecord(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SignRecord(ctx, r.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("sign twice: %v", err)
	}
	if _, err := f.svc.SaveRecord(ctx, r.ID, 2, "<p>x</p>"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("save on signed: %v", err)
	}
	v1 := r.Live.ID
	restored, err := f.svc.RestoreVersion(ctx, r.ID, v1)
	if err != nil || restored.Version != 3 {
		t.Fatalf("restore v1: %v %+v", err, restored)
	}
	if live, _ := f.repo.LiveVersion(ctx, nil, r.ID); live.HTML != r.Live.HTML || live.Signed() {
		t.Fatalf("restored live = %+v", live)
	}
	if _, err := f.svc.RestoreVersion(ctx, r.ID, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown version: %v", err)
	}
}

func TestColumnsRules(t *testing.T) {
	t.Parallel()
	f := newFixture()
	if _, err := f.svc.AddColumn(as(f.nurse), "cardiology", patients.NewColumn{Label: "X", Type: "text"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nurse adds a column: %v", err)
	}
	if len(f.tx.audit) != 1 || f.tx.audit[0].Action != "deny" {
		t.Fatalf("audit = %+v, want one deny row", f.tx.audit)
	}
	c, err := f.svc.AddColumn(as(f.head), "cardiology", patients.NewColumn{Label: "CNAS no.", Type: "number"})
	if err != nil || c.Key != "cnas-no" {
		t.Fatalf("head adds a column: %v %+v", err, c)
	}
	c, _ = f.svc.AddColumn(as(f.head), "cardiology", patients.NewColumn{Label: "CNAS no.", Type: "number"})
	if c.Key != "cnas-no-2" {
		t.Fatalf("taken key -> %q", c.Key)
	}
	if _, err := f.svc.AddColumn(as(f.head), "cardiology", patients.NewColumn{Label: "Y", Type: "colour"}); fields(err)["type"] == "" {
		t.Fatalf("unknown type: %v", err)
	}
	if err := f.svc.RemoveColumn(as(f.head), "cardiology", "mrn"); !errors.Is(err, domain.ErrNotAllowed) {
		t.Fatalf("remove built-in: %v", err)
	}
	if err := f.svc.RemoveColumn(as(f.head), "cardiology", "note"); err != nil {
		t.Fatalf("remove custom: %v", err)
	}
}

func TestCommentsVitalsMedications(t *testing.T) {
	t.Parallel()
	f := newFixture()
	r, _ := f.svc.Admit(as(f.head), newPatient())

	c, err := f.svc.AddComment(as(f.head), r.ID, patients.NewComment{Body: "@Rania Djebbar please check"})
	if err != nil || len(c.Mentions) != 1 || c.Mentions[0] != f.nurse.StaffID || c.Section != "Clinical notes" {
		t.Fatalf("comment: %v %+v", err, c)
	}
	if len(f.repo.notes) != 1 || f.repo.notes[0].Kind != "record" || *f.repo.notes[0].StaffID != f.nurse.StaffID {
		t.Fatalf("notifications = %+v", f.repo.notes)
	}
	if _, err := f.svc.AddComment(as(f.head), r.ID, patients.NewComment{Body: " "}); fields(err)["body"] == "" {
		t.Fatalf("empty comment: %v", err)
	}

	if _, err := f.svc.AddVital(as(f.nurse), r.ID, patients.Vital{Label: "SpO₂", Value: "86", Unit: "%", State: "critical"}); err != nil {
		t.Fatal(err)
	}
	if len(f.repo.notes) != 2 || f.repo.notes[1].Kind != "alert" {
		t.Fatalf("critical vital: notifications = %+v", f.repo.notes)
	}
	if _, err := f.svc.AddVital(as(f.nurse), r.ID, patients.Vital{Label: "HR", Value: "80", State: "fine"}); fields(err)["state"] == "" {
		t.Fatalf("bad state: %v", err)
	}

	if _, err := f.svc.AddMedication(as(f.head), r.ID, patients.Medication{Name: "Bisoprolol", Dose: "2.5 mg", Frequency: "Once daily"}, ""); err != nil {
		t.Fatal(err)
	}
	m, err := f.svc.AddMedication(as(f.head), r.ID, patients.Medication{Name: "bisoprolol", Dose: "5 mg", Frequency: "Once daily"}, "2026-12-02")
	if err != nil || m.PrescribedBy != f.head.Name || m.Since.Day() != 2 {
		t.Fatalf("dose change: %v %+v", err, m)
	}
	if len(f.repo.stopped) != 1 || f.repo.events[len(f.repo.events)-1].Text != "changed bisoprolol from 2.5 mg to 5 mg" {
		t.Fatalf("stopped %v, last event %q", f.repo.stopped, f.repo.events[len(f.repo.events)-1].Text)
	}
}

func TestShare(t *testing.T) {
	t.Parallel()
	f := newFixture()
	p := newPatient()
	p.CNAS, p.Custom = "16 8204 1132 47", map[string]any{"note": "private"}
	r, _ := f.svc.Admit(as(f.head), p)
	var oran patients.Peer
	for _, peer := range f.repo.peers {
		if !peer.IsSelf {
			oran = peer
		}
	}
	tooLate := f.now.Add(31 * 24 * time.Hour)
	cases := []struct {
		name string
		in   patients.ShareInput
		want string
	}{
		{"no purpose", patients.ShareInput{HospitalID: oran.ID.String()}, "purpose"},
		{"past expiry", patients.ShareInput{HospitalID: oran.ID.String(), Purpose: "x", ExpiresAt: &f.now}, "expiresAt"},
		{"over 30 days", patients.ShareInput{HospitalID: oran.ID.String(), Purpose: "x", ExpiresAt: &tooLate}, "expiresAt"},
		{"self", patients.ShareInput{HospitalID: f.repo.self.ID.String(), Purpose: "x"}, "hospitalId"},
	}
	for _, c := range cases {
		if _, err := f.svc.ShareRecord(as(f.head), r.ID, c.in); fields(err)[c.want] == "" {
			t.Errorf("%s: %v, want a validation error on %s", c.name, err, c.want)
		}
	}
	if _, err := f.svc.ShareRecord(as(f.head), r.ID, patients.ShareInput{HospitalID: uuid.New().String(), Purpose: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown hospital: %v", err)
	}
	got, err := f.svc.ShareRecord(as(f.head), r.ID, patients.ShareInput{HospitalID: oran.ID.String(), Purpose: "Second opinion"})
	if err != nil || len(got.Shares) != 1 || !got.Shares[0].ExpiresAt.Equal(f.now.Add(7*24*time.Hour)) {
		t.Fatalf("share: %v %+v", err, got.Shares)
	}
	if len(f.repo.outbox) != 1 || f.repo.outbox[0].Type != "share.granted" || f.repo.outbox[0].ToPeers[0] != oran.ID {
		t.Fatalf("outbox = %+v", f.repo.outbox)
	}
	data := string(f.repo.outbox[0].Data)
	if !strings.Contains(data, `"cnas":"16 8204 1132 47"`) || strings.Contains(data, "private") {
		t.Fatalf("share.granted carries only shared custom columns: %s", data)
	}
}

func TestSanitize(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		`<h3>T</h3><p>a <strong>b</strong> <em>c</em><br/></p>`:  `<h3>T</h3><p>a <strong>b</strong> <em>c</em><br></p>`,
		`<ul><li>x</li></ul><ol><li>y</li></ol>`:                 `<ul><li>x</li></ul><ol><li>y</li></ol>`,
		`<p style="color:red" onclick="x()">hi</p>`:              `<p>hi</p>`,
		`<script>alert(1)</script><p>ok</p>`:                     `<p>ok</p>`,
		`<a href="https://x.dz/a?b=1&c=2" target="_blank">l</a>`: `<a href="https://x.dz/a?b=1&amp;c=2">l</a>`,
		`<a href="javascript:alert(1)">l</a>`:                    `<a>l</a>`,
		`<a href="mailto:a@b.dz">m</a>`:                          `<a href="mailto:a@b.dz">m</a>`,
		`<table><tr><td>cell</td></tr></table>`:                  `cell`,
		`<img src=x onerror=alert(1)>text`:                       `text`,
		`1 &lt; 2 &amp; <b>3</b>`:                                `1 &lt; 2 &amp; 3`,
		`<p><iframe src="x">inner</iframe>after</p>`:             `<p>after</p>`,
		`<style>p{}</style><!-- c --><p>x</p>`:                   `<p>x</p>`,
	}
	for in, want := range cases {
		if got := patients.Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestColumnKey(t *testing.T) {
	t.Parallel()
	for label, want := range map[string]string{"CNAS no.": "cnas-no", "  Weight (kg) ": "weight-kg", "Né(e) à": "n-e"} {
		if got := patients.ColumnKey(label); got != want {
			t.Errorf("ColumnKey(%q) = %q, want %q", label, got, want)
		}
	}
}
