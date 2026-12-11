package workflows_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var (
	now    = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	self   = uuid.New()
	oran   = uuid.New()
	consta = uuid.New()
	actor  = domain.Actor{StaffID: uuid.New(), Name: "Dr. Yacine Haddad"}
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return now }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

// world fakes the database, the outbox and the audit log.
type world struct {
	wfs     map[uuid.UUID]workflows.Workflow
	audits  []domain.AuditEntry
	emitted []domain.PeerEvent
	events  []domain.Event
	runs    map[uuid.UUID]workflows.Run
	notices []domain.Notice
}

func newWorld() *world {
	return &world{wfs: map[uuid.UUID]workflows.Workflow{}, runs: map[uuid.UUID]workflows.Run{}}
}

func (w *world) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, "tx")
}
func (w *world) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	w.audits = append(w.audits, e)
	return nil
}
func (w *world) Emit(_ context.Context, _ domain.Tx, e domain.PeerEvent) (domain.EmittedEvent, error) {
	w.emitted = append(w.emitted, e)
	return domain.EmittedEvent{ID: uuid.New()}, nil
}
func (w *world) Publish(_ context.Context, _ domain.Tx, e domain.Event) error {
	w.events = append(w.events, e)
	return nil
}
func (w *world) ListPeers(context.Context, domain.Tx) ([]platform.Hospital, error) {
	return []platform.Hospital{
		{ID: self, Node: "node-a", Name: "CHU Alger", IsSelf: true},
		{ID: oran, Node: "node-b", Name: "CHU Oran"},
		{ID: consta, Node: "node-c", Name: "CHU Constantine"},
	}, nil
}
func (w *world) ListWorkflows(context.Context, domain.Tx) ([]workflows.Workflow, error) {
	var out []workflows.Workflow
	for _, wf := range w.wfs {
		out = append(out, wf)
	}
	return out, nil
}
func (w *world) Workflow(_ context.Context, _ domain.Tx, id uuid.UUID) (workflows.Workflow, error) {
	wf, ok := w.wfs[id]
	if !ok {
		return wf, domain.ErrNotFound
	}
	return wf, nil
}
func (w *world) WorkflowForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflows.Workflow, error) {
	return w.Workflow(ctx, tx, id)
}
func (w *world) NextWorkflowNumber(context.Context, domain.Tx) (int, error) {
	n := 0
	for _, wf := range w.wfs {
		var c int
		if _, err := fmt.Sscanf(wf.Code, "WF-%d", &c); err == nil && wf.Local() && c > n {
			n = c
		}
	}
	return n + 1, nil
}
func (w *world) InsertWorkflow(_ context.Context, _ domain.Tx, wf workflows.Workflow, _ time.Time) error {
	w.wfs[wf.ID] = wf
	return nil
}
func (w *world) SaveWorkflow(_ context.Context, _ domain.Tx, wf workflows.Workflow, _ time.Time) (int, error) {
	if w.wfs[wf.ID].Version != wf.Version {
		return 0, domain.ErrConflict
	}
	wf.Version++
	w.wfs[wf.ID] = wf
	return wf.Version, nil
}
func (w *world) received(origin uuid.UUID, code string) (workflows.Workflow, bool) {
	for _, wf := range w.wfs {
		if wf.OriginPeerID != nil && *wf.OriginPeerID == origin && wf.Code == code {
			return wf, true
		}
	}
	return workflows.Workflow{}, false
}
func (w *world) UpsertReceivedWorkflow(_ context.Context, _ domain.Tx, wf workflows.Workflow, _ time.Time) (bool, error) {
	old, ok := w.received(*wf.OriginPeerID, wf.Code)
	if ok {
		if old.PublishedVersion > wf.PublishedVersion {
			return false, nil
		}
		wf.ID, wf.Version = old.ID, old.Version+1
	} else {
		wf.Version = 1
	}
	w.wfs[wf.ID] = wf
	return true, nil
}
func (w *world) ArchiveReceivedWorkflow(_ context.Context, _ domain.Tx, origin uuid.UUID, code string, v int, _ time.Time) (bool, error) {
	old, ok := w.received(origin, code)
	if !ok || old.PublishedVersion > v || old.Status == workflows.StatusArchived {
		return false, nil
	}
	old.Status = workflows.StatusArchived
	w.wfs[old.ID] = old
	return true, nil
}
func (w *world) ReceivedWorkflowID(_ context.Context, _ domain.Tx, origin uuid.UUID, code string) (uuid.UUID, error) {
	if wf, ok := w.received(origin, code); ok {
		return wf.ID, nil
	}
	return uuid.Nil, domain.ErrNotFound
}

func (w *world) service() *workflows.Service {
	return workflows.NewService(workflows.Deps{
		Tx: w, Repo: w, Audit: w, Events: w, Publish: w, Notifier: w, Clock: fixedClock{}, IDs: newIDs{},
	})
}

// add stores a valid local definition.
func (w *world) add(mut func(*workflows.Workflow)) workflows.Workflow {
	wf := workflows.Workflow{
		ID: uuid.New(), Code: "WF-014", Title: "Blood transfer request", Danger: "critical", Resource: "Blood bank",
		ResourceType: "blood", MaxResponders: 3, Roles: []string{"On-call doctor"}, ResponseMinutes: 10,
		Fields: []workflows.Field{{ID: "units", Label: "Units", Type: "number", Required: true}},
		Nodes:  workflows.DefaultNodes(), Status: workflows.StatusActive, PublishedVersion: 1, Version: 1, DefinedBy: "Dr. Test",
	}
	if mut != nil {
		mut(&wf)
	}
	w.wfs[wf.ID] = wf
	return wf
}

func signedIn() context.Context { return domain.WithActor(context.Background(), actor) }

func draftOf(wf workflows.Workflow) workflows.Draft {
	return workflows.Draft{
		Title: wf.Title, Description: wf.Description, Danger: wf.Danger, Resource: wf.Resource, ResourceType: wf.ResourceType,
		Targets: wf.Targets, NearestFirst: wf.NearestFirst, MaxResponders: wf.MaxResponders, Roles: wf.Roles,
		Fields: wf.Fields, ResponseMinutes: wf.ResponseMinutes, Escalate: wf.Escalate, EscalateTo: wf.EscalateTo,
		NotifySMS: wf.NotifySMS, Banner: wf.Banner, Nodes: wf.Nodes,
	}
}

func fields(err error) map[string]string {
	var v *domain.ValidationError
	if errors.As(err, &v) {
		return v.Fields
	}
	return nil
}

func TestCreateDraft(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.add(nil)
	got, err := w.service().CreateDraft(signedIn())
	if err != nil {
		t.Fatal(err)
	}
	if got.Code != "WF-015" || got.Status != workflows.StatusDraft || got.Hospital != self || got.DefinedBy != actor.Name {
		t.Fatalf("draft = %+v", got)
	}
	if len(w.audits) != 1 || w.audits[0].Action != "created" || len(w.emitted) != 0 {
		t.Fatalf("audits %v, emitted %v", w.audits, w.emitted)
	}
	if _, err := w.service().CreateDraft(context.Background()); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("anonymous draft err = %v", err)
	}
}

func TestSave(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		mut     func(*workflows.Draft)
		version *int
		field   string
		err     error
	}{
		{name: "empty title", mut: func(d *workflows.Draft) { d.Title = "  " }, field: "title"},
		{name: "unknown danger", mut: func(d *workflows.Draft) { d.Danger = "extreme" }, field: "danger"},
		{name: "four responders", mut: func(d *workflows.Draft) { d.MaxResponders = 4 }, field: "maxResponders"},
		{name: "banner below critical", mut: func(d *workflows.Draft) { d.Danger, d.Banner = "high", true }, field: "banner"},
		{name: "select without options", mut: func(d *workflows.Draft) {
			d.Fields = []workflows.Field{{ID: "x", Label: "X", Type: "select"}}
		}, field: "fields"},
		{name: "duplicate field id", mut: func(d *workflows.Draft) {
			d.Fields = []workflows.Field{{ID: "x", Label: "X", Type: "text"}, {ID: "x", Label: "Y", Type: "text"}}
		}, field: "fields"},
		{name: "this node as target", mut: func(d *workflows.Draft) { d.Targets = []uuid.UUID{self} }, field: "targets"},
		{name: "unknown target", mut: func(d *workflows.Draft) { d.Targets = []uuid.UUID{uuid.New()} }, field: "targets"},
		{name: "unknown block kind", mut: func(d *workflows.Draft) { d.Nodes = []workflows.Node{{ID: "n", Kind: "teleport"}} }, field: "nodes"},
		{name: "stale version", version: new(int), err: domain.ErrConflict},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld()
			wf := w.add(nil)
			d := draftOf(wf)
			if tc.mut != nil {
				tc.mut(&d)
			}
			_, err := w.service().Save(signedIn(), wf.ID, tc.version, d)
			if tc.field != "" {
				if _, ok := fields(err)[tc.field]; !ok {
					t.Fatalf("err = %v, want a validation error on %s", err, tc.field)
				}
			} else if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if len(w.audits) != 0 || w.wfs[wf.ID].Version != 1 {
				t.Fatal("a refused save changed something")
			}
		})
	}

	t.Run("saves without publishing", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		wf := w.add(nil)
		d := draftOf(wf)
		d.Title, d.Targets, d.Roles = "  Blood products  ", []uuid.UUID{oran}, []string{" Pharmacist ", "Pharmacist", ""}
		v := 1
		got, err := w.service().Save(signedIn(), wf.ID, &v, d)
		if err != nil {
			t.Fatal(err)
		}
		if got.Title != "Blood products" || got.Version != 2 || !slices.Equal(got.Roles, []string{"Pharmacist"}) ||
			got.PublishedVersion != 1 || got.Status != workflows.StatusActive {
			t.Fatalf("saved = %+v", got)
		}
		if len(w.emitted) != 0 || len(w.audits) != 1 || w.audits[0].Action != "edited" {
			t.Fatalf("emitted %v, audits %v", w.emitted, w.audits)
		}
	})

	t.Run("a received definition is read-only", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		wf := w.add(func(wf *workflows.Workflow) { wf.OriginPeerID = &oran })
		if _, err := w.service().Save(signedIn(), wf.ID, nil, draftOf(wf)); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("err = %v", err)
		}
		if _, err := w.service().Publish(signedIn(), wf.ID); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("publish err = %v", err)
		}
		if _, err := w.service().SetStatus(signedIn(), wf.ID, workflows.StatusArchived); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("archive err = %v", err)
		}
	})
}

func TestPublish(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		targets []uuid.UUID
		to      []string
		data    []string
	}{
		{name: "every hospital", to: []string{"all"}},
		{name: "chosen hospitals", targets: []uuid.UUID{oran, consta}, to: []string{"node-b", "node-c"}, data: []string{"node-b", "node-c"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld()
			wf := w.add(func(wf *workflows.Workflow) {
				wf.Status, wf.PublishedVersion, wf.Targets = workflows.StatusDraft, 0, tc.targets
			})
			got, err := w.service().Publish(signedIn(), wf.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != workflows.StatusActive || got.PublishedVersion != 1 || got.PublishedAt == nil || got.Version != 2 {
				t.Fatalf("published = %+v", got)
			}
			if len(w.emitted) != 1 {
				t.Fatalf("emitted %v", w.emitted)
			}
			e := w.emitted[0]
			d := e.Data.(workflows.PublishedData)
			if e.Type != workflows.TypeWorkflowPublished || e.AggregateID != wf.ID || !slices.Equal(e.To, tc.to) ||
				!slices.Equal(d.Targets, tc.data) || d.PublishedVersion != 1 || d.Code != "WF-014" {
				t.Fatalf("event = %+v", e)
			}
			if w.audits[0].Action != "published" {
				t.Fatalf("audit %v", w.audits)
			}
		})
	}

	t.Run("an invalid definition is not published", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		wf := w.add(func(wf *workflows.Workflow) {
			wf.Status, wf.PublishedVersion, wf.MaxResponders = workflows.StatusDraft, 0, 4
		})
		if _, err := w.service().Publish(signedIn(), wf.ID); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("err = %v", err)
		}
		if len(w.emitted) != 0 {
			t.Fatal("emitted")
		}
	})
}

func TestSetStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		from      string
		published int
		to        string
		event     string
		action    string
		err       error
	}{
		{name: "archive an active one", from: workflows.StatusActive, published: 1, to: workflows.StatusArchived,
			event: workflows.TypeWorkflowArchived, action: "archived"},
		{name: "archive a draft", from: workflows.StatusDraft, to: workflows.StatusArchived, action: "archived"},
		{name: "restore an archived one", from: workflows.StatusArchived, published: 2, to: workflows.StatusActive,
			event: workflows.TypeWorkflowPublished, action: "restored"},
		{name: "restore a never published one", from: workflows.StatusArchived, to: workflows.StatusActive, err: domain.ErrValidation},
		{name: "set draft", from: workflows.StatusActive, published: 1, to: workflows.StatusDraft, err: domain.ErrValidation},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld()
			wf := w.add(func(wf *workflows.Workflow) { wf.Status, wf.PublishedVersion = tc.from, tc.published })
			got, err := w.service().SetStatus(signedIn(), wf.ID, tc.to)
			if tc.err != nil {
				if !errors.Is(err, tc.err) {
					t.Fatalf("err = %v, want %v", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.to || got.PublishedVersion != tc.published {
				t.Fatalf("got %+v", got)
			}
			switch {
			case tc.event == "" && len(w.emitted) != 0:
				t.Fatalf("emitted %v", w.emitted)
			case tc.event != "" && (len(w.emitted) != 1 || w.emitted[0].Type != tc.event):
				t.Fatalf("emitted %v, want %s", w.emitted, tc.event)
			}
			if w.audits[0].Action != tc.action {
				t.Fatalf("audit %v", w.audits)
			}
		})
	}
}

func TestPublishActive(t *testing.T) {
	t.Parallel()
	w := newWorld()
	active := w.add(nil)
	w.add(func(wf *workflows.Workflow) {
		wf.Code, wf.Status, wf.PublishedVersion = "WF-016", workflows.StatusDraft, 0
	})
	w.add(func(wf *workflows.Workflow) { wf.Code, wf.Status = "WF-002", workflows.StatusArchived })
	w.add(func(wf *workflows.Workflow) { wf.Code, wf.OriginPeerID = "WF-001", &oran })
	if err := w.service().PublishActive(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.emitted) != 1 || w.emitted[0].AggregateID != active.ID {
		t.Fatalf("emitted %v, want only the local active definition", w.emitted)
	}
}

func published(mut func(*workflows.PublishedData)) []byte {
	d := workflows.PublishedData{
		Code: "WF-014", Title: "Blood transfer request", Danger: "critical", Resource: "Blood bank", ResourceType: "blood",
		Targets: []string{"node-a", "node-z"}, MaxResponders: 3, Roles: []string{"On-call doctor"},
		Fields:          []workflows.Field{{ID: "units", Label: "Units", Type: "number", Required: true}},
		ResponseMinutes: 10, Banner: true, Nodes: workflows.DefaultNodes(), PublishedVersion: 2, DefinedBy: "Dr. Benali",
		PublishedAt: now.Add(-time.Hour),
	}
	if mut != nil {
		mut(&d)
	}
	b, _ := json.Marshal(d)
	return b
}

func TestApplyPublished(t *testing.T) {
	t.Parallel()

	t.Run("stores a copy owned by the sender", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		if err := w.service().ApplyPublished(context.Background(), "tx", "node-b", published(nil)); err != nil {
			t.Fatal(err)
		}
		got, ok := w.received(oran, "WF-014")
		if !ok || got.Status != workflows.StatusActive || got.PublishedVersion != 2 || got.DefinedBy != "Dr. Benali" {
			t.Fatalf("copy = %+v, %v", got, ok)
		}
		if !slices.Equal(got.Targets, []uuid.UUID{self}) {
			t.Fatalf("targets = %v, want this node only (node-z is unknown)", got.Targets)
		}
		if len(w.audits) != 1 || w.audits[0].Action != "received" || w.audits[0].ActorID != nil ||
			!strings.Contains(w.audits[0].Target, "CHU Oran") {
			t.Fatalf("audits %v", w.audits)
		}
	})

	t.Run("an older version does not replace a newer one", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		svc := w.service()
		if err := svc.ApplyPublished(context.Background(), "tx", "node-b", published(nil)); err != nil {
			t.Fatal(err)
		}
		old := published(func(d *workflows.PublishedData) { d.PublishedVersion, d.Title = 1, "Old title" })
		if err := svc.ApplyPublished(context.Background(), "tx", "node-b", old); err != nil {
			t.Fatal(err)
		}
		if got, _ := w.received(oran, "WF-014"); got.Title != "Blood transfer request" || len(w.audits) != 1 {
			t.Fatalf("copy = %+v after an older event, audits %d", got, len(w.audits))
		}
		newer := published(func(d *workflows.PublishedData) { d.PublishedVersion, d.Title = 3, "New title" })
		if err := svc.ApplyPublished(context.Background(), "tx", "node-b", newer); err != nil {
			t.Fatal(err)
		}
		if got, _ := w.received(oran, "WF-014"); got.Title != "New title" || len(w.wfs) != 1 {
			t.Fatalf("copy = %+v after a newer event (%d rows)", got, len(w.wfs))
		}
	})

	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name   string
			origin string
			data   []byte
			err    error
		}{
			{name: "not JSON", origin: "node-b", data: []byte("{"), err: domain.ErrValidation},
			{name: "no code", origin: "node-b", data: published(func(d *workflows.PublishedData) { d.Code = "" }), err: domain.ErrValidation},
			{name: "bad danger", origin: "node-b", data: published(func(d *workflows.PublishedData) { d.Danger = "x" }), err: domain.ErrValidation},
			{name: "unknown origin", origin: "node-z", data: published(nil), err: domain.ErrNotFound},
			{name: "from itself", origin: "node-a", data: published(nil), err: domain.ErrNotFound},
		}
		for _, tc := range tests {
			w := newWorld()
			if err := w.service().ApplyPublished(context.Background(), "tx", tc.origin, tc.data); !errors.Is(err, tc.err) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.err)
			}
			if len(w.wfs) != 0 {
				t.Errorf("%s: stored a copy", tc.name)
			}
		}
	})
}

func TestApplyArchived(t *testing.T) {
	t.Parallel()
	w := newWorld()
	svc := w.service()
	if err := svc.ApplyPublished(context.Background(), "tx", "node-b", published(nil)); err != nil {
		t.Fatal(err)
	}
	archived := func(v int) []byte {
		b, _ := json.Marshal(workflows.ArchivedData{Code: "WF-014", PublishedVersion: v})
		return b
	}
	if err := svc.ApplyArchived(context.Background(), "tx", "node-b", archived(1)); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.received(oran, "WF-014"); got.Status != workflows.StatusActive {
		t.Fatal("an archive of an older version archived the copy")
	}
	if err := svc.ApplyArchived(context.Background(), "tx", "node-b", archived(2)); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.received(oran, "WF-014"); got.Status != workflows.StatusArchived {
		t.Fatalf("copy = %+v", got)
	}
	if err := svc.ApplyArchived(context.Background(), "tx", "node-b", []byte(`{"code":""}`)); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("empty code err = %v", err)
	}
}

func TestListMarksTheDefiningHospital(t *testing.T) {
	t.Parallel()
	w := newWorld()
	local := w.add(nil)
	remote := w.add(func(wf *workflows.Workflow) { wf.OriginPeerID = &oran })
	list, err := w.service().List(signedIn())
	if err != nil {
		t.Fatal(err)
	}
	for _, wf := range list {
		want := self
		if wf.ID == remote.ID {
			want = oran
		}
		if wf.Hospital != want {
			t.Fatalf("%s hospital = %s, want %s", wf.ID, wf.Hospital, want)
		}
	}
	if len(list) != 2 || local.ID == remote.ID {
		t.Fatalf("list = %v", list)
	}
}
