package workflows_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func (w *world) ListRuns(context.Context, domain.Tx, int) ([]workflows.Run, error) {
	var out []workflows.Run
	for _, r := range w.runs {
		out = append(out, r)
	}
	return out, nil
}
func (w *world) RunForUpdate(_ context.Context, _ domain.Tx, id uuid.UUID) (workflows.Run, error) {
	r, ok := w.runs[id]
	if !ok {
		return r, domain.ErrNotFound
	}
	r.Responses = slices.Clone(r.Responses)
	return r, nil
}
func (w *world) InsertRun(_ context.Context, _ domain.Tx, r workflows.Run) (bool, error) {
	if _, ok := w.runs[r.ID]; ok {
		return false, nil
	}
	w.runs[r.ID] = r
	return true, nil
}
func (w *world) InsertRunResponse(_ context.Context, _ domain.Tx, id uuid.UUID, a workflows.Response) (bool, error) {
	r := w.runs[id]
	for _, old := range r.Responses {
		if old.PeerID == a.PeerID {
			return false, nil
		}
	}
	r.Responses = append(r.Responses, a)
	w.runs[id] = r
	return true, nil
}
func (w *world) SaveRunStatus(_ context.Context, _ domain.Tx, r workflows.Run, _ time.Time) (int, error) {
	old := w.runs[r.ID]
	if old.Version != r.Version {
		return 0, domain.ErrConflict
	}
	old.Status, old.Version = r.Status, r.Version+1
	w.runs[r.ID] = old
	return old.Version, nil
}
func (w *world) Notify(_ context.Context, _ domain.Tx, n domain.Notice) error {
	w.notices = append(w.notices, n)
	return nil
}

// addRun stores a pending run, outgoing to Oran and Constantine unless mut changes it.
func (w *world) addRun(mut func(*workflows.Run)) workflows.Run {
	launcher := actor.StaffID
	r := workflows.Run{
		ID: uuid.New(), WorkflowID: uuid.New(), WorkflowVersion: 1, FromPeerID: self, ToPeerIDs: []uuid.UUID{oran, consta},
		LaunchedBy: &launcher, Title: "Blood transfer request", Danger: "critical", Values: map[string]string{},
		Status: workflows.RunPending, DueAt: now.Add(10 * time.Minute), CreatedAt: now.Add(-time.Minute), MaxResponders: 3,
		Version: 1,
	}
	if mut != nil {
		mut(&r)
	}
	w.runs[r.ID] = r
	return r
}

func incoming(r *workflows.Run) {
	r.FromPeerID, r.ToPeerIDs, r.LaunchedBy = oran, []uuid.UUID{self, consta}, nil
}

func TestLaunch(t *testing.T) {
	t.Parallel()

	t.Run("sends a pending run to the definition's targets", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		wf := w.add(nil)
		got, err := w.service().Launch(signedIn(), wf.ID, workflows.Launch{Values: map[string]string{"units": " 4 "}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Direction != workflows.Outgoing || got.Shown != workflows.RunPending || got.FromPeerID != self ||
			!got.DueAt.Equal(now.Add(10*time.Minute)) || got.Values["units"] != "4" || len(got.ToPeerIDs) != 2 {
			t.Fatalf("run = %+v", got)
		}
		if len(w.emitted) != 1 {
			t.Fatalf("emitted %v", w.emitted)
		}
		e := w.emitted[0]
		d := e.Data.(workflows.RunCreatedData)
		to := slices.Sorted(slices.Values(e.To))
		if e.Type != workflows.TypeRunCreated || e.AggregateID != got.ID || !slices.Equal(to, []string{"node-b", "node-c"}) ||
			d.RunID != got.ID || d.Workflow.Code != "WF-014" || d.LaunchedBy != actor.Name || d.MaxResponders != 3 {
			t.Fatalf("event = %+v", e)
		}
		if w.audits[0].Action != "launched" || w.events[0].Name != domain.EventRequest {
			t.Fatalf("audits %v, events %v", w.audits, w.events)
		}
	})

	t.Run("chosen targets", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		wf := w.add(func(wf *workflows.Workflow) { wf.Targets = []uuid.UUID{oran, consta} })
		got, err := w.service().Launch(signedIn(), wf.ID, workflows.Launch{
			Values: map[string]string{"units": "2"}, Targets: []uuid.UUID{consta},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.ToPeerIDs, []uuid.UUID{consta}) || !slices.Equal(w.emitted[0].To, []string{"node-c"}) {
			t.Fatalf("to = %v, event to %v", got.ToPeerIDs, w.emitted[0].To)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		select3 := workflows.Field{ID: "blood", Label: "Blood", Type: "select", Options: []string{"O-", "O+"}}
		tests := []struct {
			name   string
			mut    func(*workflows.Workflow)
			values map[string]string
			to     []uuid.UUID
			field  string
			err    error
		}{
			{name: "missing required value", values: map[string]string{}, field: "values.units"},
			{name: "not a number", values: map[string]string{"units": "four"}, field: "values.units"},
			{name: "unknown field", values: map[string]string{"units": "1", "mrn": "x"}, field: "values.mrn"},
			{name: "not an option", mut: func(wf *workflows.Workflow) { wf.Fields = append(wf.Fields, select3) },
				values: map[string]string{"units": "1", "blood": "AB"}, field: "values.blood"},
			{name: "this node as target", values: map[string]string{"units": "1"}, to: []uuid.UUID{self}, field: "targets"},
			{name: "target outside the definition", mut: func(wf *workflows.Workflow) { wf.Targets = []uuid.UUID{oran} },
				values: map[string]string{"units": "1"}, to: []uuid.UUID{consta}, field: "targets"},
			{name: "received definition", mut: func(wf *workflows.Workflow) { wf.OriginPeerID = &oran },
				values: map[string]string{"units": "1"}, err: domain.ErrForbidden},
			{name: "draft", mut: func(wf *workflows.Workflow) { wf.Status = workflows.StatusDraft },
				values: map[string]string{"units": "1"}, err: domain.ErrConflict},
		}
		for _, tc := range tests {
			w := newWorld()
			wf := w.add(tc.mut)
			_, err := w.service().Launch(signedIn(), wf.ID, workflows.Launch{Values: tc.values, Targets: tc.to})
			if tc.field != "" {
				if _, ok := fields(err)[tc.field]; !ok {
					t.Errorf("%s: err = %v, want a validation error on %s", tc.name, err, tc.field)
				}
			} else if !errors.Is(err, tc.err) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.err)
			}
			if len(w.runs) != 0 || len(w.emitted) != 0 {
				t.Errorf("%s: a refused launch stored or sent a run", tc.name)
			}
		}
	})
}

func created(mut func(*workflows.RunCreatedData)) []byte {
	d := workflows.RunCreatedData{
		RunID: uuid.New(), Title: "Blood transfer request", Detail: "WF-014 · sent to 2 hospitals", Danger: "critical",
		Values: map[string]string{"units": "4"}, Targets: []string{"node-a", "node-c"}, MaxResponders: 3,
		DueAt: now.Add(10 * time.Minute), CreatedAt: now, LaunchedBy: "Dr. Benali",
	}
	_ = json.Unmarshal(published(nil), &d.Workflow)
	if mut != nil {
		mut(&d)
	}
	b, _ := json.Marshal(d)
	return b
}

func TestApplyCreated(t *testing.T) {
	t.Parallel()

	t.Run("stores the definition and the run, and tells the staff once", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		svc := w.service()
		raw := created(nil)
		for range 2 {
			if err := svc.ApplyCreated(context.Background(), "tx", "node-b", raw); err != nil {
				t.Fatal(err)
			}
		}
		def, ok := w.received(oran, "WF-014")
		if !ok || len(w.runs) != 1 {
			t.Fatalf("definition %v, runs %d", ok, len(w.runs))
		}
		var run workflows.Run
		for _, r := range w.runs {
			run = r
		}
		if run.WorkflowID != def.ID || run.FromPeerID != oran || !slices.Equal(run.ToPeerIDs, []uuid.UUID{self, consta}) ||
			run.LaunchedBy != nil || run.Status != workflows.RunPending || run.Values["units"] != "4" {
			t.Fatalf("run = %+v", run)
		}
		if len(w.notices) != 1 || w.notices[0].StaffID != nil || w.notices[0].Kind != domain.NoticeRequest ||
			*w.notices[0].RunID != run.ID {
			t.Fatalf("notices %v", w.notices)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name, origin string
			data         []byte
			err          error
		}{
			{name: "not addressed to this node", origin: "node-b",
				data: created(func(d *workflows.RunCreatedData) { d.Targets = []string{"node-c"} }), err: domain.ErrValidation},
			{name: "four responders", origin: "node-b",
				data: created(func(d *workflows.RunCreatedData) { d.MaxResponders = 4 }), err: domain.ErrValidation},
			{name: "no run id", origin: "node-b",
				data: created(func(d *workflows.RunCreatedData) { d.RunID = uuid.Nil }), err: domain.ErrValidation},
			{name: "unknown origin", origin: "node-z", data: created(nil), err: domain.ErrNotFound},
		}
		for _, tc := range tests {
			w := newWorld()
			if err := w.service().ApplyCreated(context.Background(), "tx", tc.origin, tc.data); !errors.Is(err, tc.err) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.err)
			}
			if len(w.runs) != 0 || len(w.notices) != 0 {
				t.Errorf("%s: stored a run", tc.name)
			}
		}
	})
}

func TestRespond(t *testing.T) {
	t.Parallel()

	t.Run("records the answer and sends it to the launching node", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		r := w.addRun(incoming)
		got, err := w.service().Respond(signedIn(), r.ID, workflows.RunDeclined, " No O- left ")
		if err != nil {
			t.Fatal(err)
		}
		if got.Shown != workflows.RunDeclined || got.Direction != workflows.Incoming || got.Note != "No O- left" ||
			got.Responder == nil || *got.Responder != actor.Name || w.runs[r.ID].Version != 2 {
			t.Fatalf("request = %+v", got)
		}
		e := w.emitted[0]
		d := e.Data.(workflows.RunAnsweredData)
		if e.Type != workflows.TypeRunAnswered || !slices.Equal(e.To, []string{"node-b"}) || d.Decision != workflows.RunDeclined ||
			d.Reason != "No O- left" || d.Responder != actor.Name {
			t.Fatalf("event = %+v", e)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name, decision, note string
			mut                  func(*workflows.Run)
			field                string
			err                  error
		}{
			{name: "decline without a note", decision: workflows.RunDeclined, mut: incoming, field: "note"},
			{name: "fulfilled is not an answer", decision: workflows.RunFulfilled, mut: incoming, field: "status"},
			{name: "outgoing request", decision: workflows.RunAccepted, err: domain.ErrForbidden},
			{name: "already answered", decision: workflows.RunAccepted, err: domain.ErrConflict,
				mut: func(r *workflows.Run) { incoming(r); r.Status = workflows.RunAccepted }},
			{name: "past due", decision: workflows.RunAccepted, err: domain.ErrConflict,
				mut: func(r *workflows.Run) { incoming(r); r.DueAt = now.Add(-time.Second) }},
		}
		for _, tc := range tests {
			w := newWorld()
			r := w.addRun(tc.mut)
			_, err := w.service().Respond(signedIn(), r.ID, tc.decision, tc.note)
			if tc.field != "" {
				if _, ok := fields(err)[tc.field]; !ok {
					t.Errorf("%s: err = %v, want a validation error on %s", tc.name, err, tc.field)
				}
			} else if !errors.Is(err, tc.err) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, tc.err)
			}
			if len(w.emitted) != 0 || len(w.runs[r.ID].Responses) != 0 {
				t.Errorf("%s: a refused answer was recorded", tc.name)
			}
		}
	})
}

func answered(decision, reason string, at time.Duration) []byte {
	b, _ := json.Marshal(workflows.RunAnsweredData{
		Decision: decision, Reason: reason, Responder: "Dr. Benali", AnsweredAt: now.Add(at),
	})
	return b
}

func withRun(raw []byte, id uuid.UUID) []byte {
	var d workflows.RunAnsweredData
	_ = json.Unmarshal(raw, &d)
	d.RunID = id
	b, _ := json.Marshal(d)
	return b
}

func TestApplyAnswered(t *testing.T) {
	t.Parallel()

	t.Run("first accept makes the run accepted", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		svc := w.service()
		r := w.addRun(nil)
		if err := svc.ApplyAnswered(context.Background(), "tx", "node-c", withRun(answered("declined", "No stock", 0), r.ID)); err != nil {
			t.Fatal(err)
		}
		if w.runs[r.ID].Status != workflows.RunPending {
			t.Fatalf("status after one decline of two = %s", w.runs[r.ID].Status)
		}
		if err := svc.ApplyAnswered(context.Background(), "tx", "node-b", withRun(answered("accepted", "", time.Minute), r.ID)); err != nil {
			t.Fatal(err)
		}
		if w.runs[r.ID].Status != workflows.RunAccepted || len(w.runs[r.ID].Responses) != 2 {
			t.Fatalf("run = %+v", w.runs[r.ID])
		}
		if len(w.notices) != 2 || *w.notices[1].StaffID != actor.StaffID {
			t.Fatalf("notices %v", w.notices)
		}
		// A second answer from the same hospital is ignored.
		if err := svc.ApplyAnswered(context.Background(), "tx", "node-b", withRun(answered("declined", "x", 2*time.Minute), r.ID)); err != nil {
			t.Fatal(err)
		}
		if len(w.runs[r.ID].Responses) != 2 || len(w.notices) != 2 {
			t.Fatal("a second answer was recorded")
		}
	})

	t.Run("every target declined", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		svc := w.service()
		r := w.addRun(nil)
		for i, n := range []string{"node-b", "node-c"} {
			if err := svc.ApplyAnswered(context.Background(), "tx", n, withRun(answered("declined", "None", time.Duration(i)*time.Minute), r.ID)); err != nil {
				t.Fatal(err)
			}
		}
		if w.runs[r.ID].Status != workflows.RunDeclined {
			t.Fatalf("status = %s", w.runs[r.ID].Status)
		}
		list, err := svc.Requests(signedIn())
		if err != nil || len(list) != 1 || list[0].Note != "None" {
			t.Fatalf("requests = %+v, %v", list, err)
		}
	})

	t.Run("refusals and unknown runs", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		svc := w.service()
		r := w.addRun(func(r *workflows.Run) { r.ToPeerIDs = []uuid.UUID{oran} })
		if err := svc.ApplyAnswered(context.Background(), "tx", "node-c", withRun(answered("accepted", "", 0), r.ID)); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("answer from a non-target err = %v", err)
		}
		if err := svc.ApplyAnswered(context.Background(), "tx", "node-b", withRun(answered("declined", "", 0), r.ID)); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("decline without reason err = %v", err)
		}
		if err := svc.ApplyAnswered(context.Background(), "tx", "node-b", withRun(answered("accepted", "", 0), uuid.New())); err != nil {
			t.Fatalf("unknown run err = %v, want it ignored", err)
		}
		if len(w.runs[r.ID].Responses) != 0 {
			t.Fatal("recorded")
		}
	})
}

func TestFulfil(t *testing.T) {
	t.Parallel()

	t.Run("tells only the hospitals whose accept counted", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		svc := w.service()
		r := w.addRun(func(r *workflows.Run) { r.MaxResponders = 1 })
		for i, n := range []string{"node-c", "node-b"} {
			if err := svc.ApplyAnswered(context.Background(), "tx", n, withRun(answered("accepted", "", time.Duration(i)*time.Minute), r.ID)); err != nil {
				t.Fatal(err)
			}
		}
		got, err := svc.Fulfil(signedIn(), r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Shown != workflows.RunFulfilled || got.Responder == nil || *got.Responder != "Dr. Benali" {
			t.Fatalf("request = %+v", got)
		}
		e := w.emitted[len(w.emitted)-1]
		if e.Type != workflows.TypeRunFulfilled || !slices.Equal(e.To, []string{"node-c"}) {
			t.Fatalf("event = %+v", e)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		pending := w.addRun(nil)
		if _, err := w.service().Fulfil(signedIn(), pending.ID); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("pending err = %v", err)
		}
		in := w.addRun(func(r *workflows.Run) { incoming(r); r.Status = workflows.RunAccepted })
		if _, err := w.service().Fulfil(signedIn(), in.ID); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("incoming err = %v", err)
		}
	})

	t.Run("the accepting hospital marks its copy fulfilled", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		r := w.addRun(func(r *workflows.Run) { incoming(r); r.Status = workflows.RunAccepted })
		b, _ := json.Marshal(workflows.RunFulfilledData{RunID: r.ID, FulfilledAt: now})
		if err := w.service().ApplyFulfilled(context.Background(), "tx", "node-c", b); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("from a hospital that did not send it err = %v", err)
		}
		if err := w.service().ApplyFulfilled(context.Background(), "tx", "node-b", b); err != nil {
			t.Fatal(err)
		}
		if w.runs[r.ID].Status != workflows.RunFulfilled {
			t.Fatalf("status = %s", w.runs[r.ID].Status)
		}
	})
}

func TestRequestsShowExpired(t *testing.T) {
	t.Parallel()
	w := newWorld()
	w.addRun(func(r *workflows.Run) { incoming(r); r.DueAt = now.Add(-time.Minute) })
	list, err := w.service().Requests(signedIn())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Shown != workflows.RunExpired || list[0].Direction != workflows.Incoming {
		t.Fatalf("requests = %+v", list)
	}
}
