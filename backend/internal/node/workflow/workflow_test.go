package workflow_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/workflow"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var now = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

type clock struct{}

func (clock) Now() time.Time { return now }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

// node is one hospital: an in-memory Repo plus what the service sent out.
type node struct {
	self    workflow.Peer
	peers   []workflow.Peer // every hospital, self included
	wfs     map[uuid.UUID]workflow.Workflow
	runs    map[uuid.UUID]workflow.Run
	resp    map[uuid.UUID]map[uuid.UUID]workflow.Response
	sent    []domain.PeerEvent
	notices []domain.Notice
	roles   map[uuid.UUID]string // staff role; default Attending physician
	closed  map[uuid.UUID]bool   // staff whose department is closed
	log     []workflow.LogEntry
	steps   []workflow.Action // steps run on this node
	svc     *workflow.Service
}

// network builds hospitals that know each other; each peer gets its own
// local id on every node, as in production.
func network(nodeIDs ...string) map[string]*node {
	out := map[string]*node{}
	for _, me := range nodeIDs {
		n := &node{wfs: map[uuid.UUID]workflow.Workflow{}, runs: map[uuid.UUID]workflow.Run{}, resp: map[uuid.UUID]map[uuid.UUID]workflow.Response{}, roles: map[uuid.UUID]string{}, closed: map[uuid.UUID]bool{}}
		for i, id := range nodeIDs {
			lat, lng := 36.0, 3.0+float64(i) // node-a, then farther east one by one
			p := workflow.Peer{ID: uuid.New(), NodeID: id, Name: "CHU " + id, IsSelf: id == me, Lat: &lat, Lng: &lng}
			n.peers = append(n.peers, p)
			if p.IsSelf {
				n.self = p
			}
		}
		n.svc = workflow.NewService(workflow.Deps{
			Tx: n, Repo: n, Audit: n, Events: n, Publish: n, Notifier: n, Clock: clock{}, IDs: newIDs{}, Steps: n,
		})
		out[me] = n
	}
	return out
}

// deliver hands every event n sent to its targets, as the relay and inbox do.
func deliver(t *testing.T, net map[string]*node, from *node) {
	t.Helper()
	events := from.sent
	from.sent = nil
	for _, e := range events {
		data, err := json.Marshal(e.Data)
		if err != nil {
			t.Fatal(err)
		}
		to := e.To
		if slices.Equal(to, []string{"all"}) {
			to = nil
			for id := range net {
				if id != from.self.NodeID {
					to = append(to, id)
				}
			}
		}
		for _, id := range to {
			if err := net[id].svc.Apply(context.Background(), "tx", from.self.NodeID, e.Type, data); err != nil {
				t.Fatalf("%s applying %s: %v", id, e.Type, err)
			}
		}
	}
}

func (n *node) peerBy(f func(workflow.Peer) bool) []workflow.Peer {
	var out []workflow.Peer
	for _, p := range n.peers {
		if f(p) {
			out = append(out, p)
		}
	}
	return out
}

func (n *node) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, "tx")
}
func (n *node) Record(context.Context, domain.Tx, domain.AuditEntry) error { return nil }
func (n *node) Publish(context.Context, domain.Tx, domain.Event) error     { return nil }
func (n *node) Notify(_ context.Context, _ domain.Tx, x domain.Notice) error {
	n.notices = append(n.notices, x)
	return nil
}
func (n *node) Emit(_ context.Context, _ domain.Tx, e domain.PeerEvent) (domain.EmittedEvent, error) {
	n.sent = append(n.sent, e)
	return domain.EmittedEvent{}, nil
}

func (n *node) ListWorkflows(context.Context, domain.Tx) ([]workflow.Workflow, error) {
	var out []workflow.Workflow
	for _, w := range n.wfs {
		out = append(out, w)
	}
	return out, nil
}
func (n *node) Workflow(_ context.Context, _ domain.Tx, id uuid.UUID) (workflow.Workflow, error) {
	w, ok := n.wfs[id]
	if !ok {
		return w, domain.ErrNotFound
	}
	return w, nil
}
func (n *node) WorkflowForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (workflow.Workflow, error) {
	return n.Workflow(ctx, tx, id)
}
func (n *node) NextWorkflowNumber(context.Context, domain.Tx) (int, error) {
	return len(n.wfs) + 1, nil
}
func (n *node) InsertWorkflow(_ context.Context, _ domain.Tx, w workflow.Workflow) error {
	n.wfs[w.ID] = w
	return nil
}
func (n *node) SaveWorkflow(_ context.Context, _ domain.Tx, w workflow.Workflow) (int64, error) {
	if n.wfs[w.ID].Version != w.Version {
		return 0, domain.ErrConflict
	}
	w.Version++
	n.wfs[w.ID] = w
	return w.Version, nil
}
func (n *node) UpsertPeerWorkflow(_ context.Context, _ domain.Tx, w workflow.Workflow) error {
	if old, ok := n.wfs[w.ID]; ok && (old.Own() || old.PublishedVersion > w.PublishedVersion) {
		return nil
	}
	n.wfs[w.ID] = w
	return nil
}
func (n *node) SelfPeer(context.Context, domain.Tx) (workflow.Peer, error) { return n.self, nil }
func (n *node) ActivePeers(context.Context, domain.Tx) ([]workflow.Peer, error) {
	return n.peerBy(func(p workflow.Peer) bool { return !p.IsSelf }), nil
}
func (n *node) PeersByIDs(_ context.Context, _ domain.Tx, ids []uuid.UUID) ([]workflow.Peer, error) {
	return n.peerBy(func(p workflow.Peer) bool { return slices.Contains(ids, p.ID) }), nil
}
func (n *node) PeersByNodes(_ context.Context, _ domain.Tx, nodes []string) ([]workflow.Peer, error) {
	return n.peerBy(func(p workflow.Peer) bool { return slices.Contains(nodes, p.NodeID) }), nil
}
func (n *node) InsertRun(_ context.Context, _ domain.Tx, r workflow.Run) error {
	r.Outgoing = r.FromPeerID == n.self.ID
	n.runs[r.ID] = r
	return nil
}
func (n *node) ListRuns(context.Context, domain.Tx) ([]workflow.Run, error) {
	var out []workflow.Run
	for _, r := range n.runs {
		out = append(out, r)
	}
	return out, nil
}
func (n *node) RunForUpdate(_ context.Context, _ domain.Tx, id uuid.UUID) (workflow.Run, error) {
	r, ok := n.runs[id]
	if !ok {
		return r, domain.ErrNotFound
	}
	return r, nil
}
func (n *node) SetRunStatus(_ context.Context, _ domain.Tx, id uuid.UUID, status string, _ time.Time) error {
	r := n.runs[id]
	r.Status = status
	n.runs[id] = r
	return nil
}
func (n *node) UpsertResponse(_ context.Context, _ domain.Tx, r workflow.Response) error {
	if n.resp[r.RunID] == nil {
		n.resp[r.RunID] = map[uuid.UUID]workflow.Response{}
	}
	n.resp[r.RunID][r.PeerID] = r
	return nil
}
func (n *node) MarkResponseFulfilled(_ context.Context, _ domain.Tx, runID, peerID uuid.UUID) error {
	r := n.resp[runID][peerID]
	r.Decision = workflow.RunFulfilled
	n.resp[runID][peerID] = r
	return nil
}
func (n *node) ResponseCounts(_ context.Context, _ domain.Tx, runID uuid.UUID) (int, int, error) {
	a, d := 0, 0
	for _, r := range n.resp[runID] {
		switch r.Decision {
		case workflow.RunAccepted, workflow.RunFulfilled:
			a++
		case workflow.RunDeclined:
			d++
		}
	}
	return a, d, nil
}
func (n *node) AcceptedPeers(_ context.Context, _ domain.Tx, runID uuid.UUID) ([]string, error) {
	var out []string
	for id, r := range n.resp[runID] {
		if r.Decision == workflow.RunAccepted {
			out = append(out, n.peerBy(func(p workflow.Peer) bool { return p.ID == id })[0].NodeID)
		}
	}
	return out, nil
}
func (n *node) CloseOverdueRuns(context.Context, domain.Tx, time.Time) ([]workflow.Closed, error) {
	return nil, nil
}
func (n *node) AskNextPeer(_ context.Context, _ domain.Tx, id uuid.UUID, _ time.Time) (*uuid.UUID, error) {
	r := n.runs[id]
	if len(r.WaitingPeerIDs) == 0 {
		return nil, nil
	}
	next := r.WaitingPeerIDs[0]
	r.ToPeerIDs, r.WaitingPeerIDs = append(slices.Clone(r.ToPeerIDs), next), r.WaitingPeerIDs[1:]
	n.runs[id] = r
	return &next, nil
}
func (n *node) ClearWaitingPeers(_ context.Context, _ domain.Tx, id uuid.UUID) error {
	r := n.runs[id]
	r.WaitingPeerIDs = nil
	n.runs[id] = r
	return nil
}
func (n *node) UnansweredPeers(_ context.Context, _ domain.Tx, id uuid.UUID) ([]string, error) {
	var out []string
	for _, p := range n.peerBy(func(p workflow.Peer) bool { return slices.Contains(n.runs[id].ToPeerIDs, p.ID) && !p.IsSelf }) {
		if _, ok := n.resp[id][p.ID]; !ok {
			out = append(out, p.NodeID)
		}
	}
	return out, nil
}
func (n *node) Run(_ context.Context, _ domain.Tx, a workflow.Action, _ workflow.StepContext) (string, error) {
	if a.Value == "fail" {
		return "", domain.ErrConflict
	}
	n.steps = append(n.steps, a)
	return "did " + a.ID + " " + a.Value, nil
}
func (n *node) Answered(_ context.Context, _ domain.Tx, runID, peerID uuid.UUID) (bool, error) {
	_, ok := n.resp[runID][peerID]
	return ok, nil
}
func (n *node) InsertRunEvent(_ context.Context, _ domain.Tx, e workflow.LogEntry) error {
	n.log = append(n.log, e)
	return nil
}
func (n *node) ListRunEvents(_ context.Context, _ domain.Tx, id uuid.UUID) ([]workflow.LogEntry, error) {
	var out []workflow.LogEntry
	for _, e := range n.log {
		if e.RunID == id {
			out = append(out, e)
		}
	}
	return out, nil
}
func (n *node) kinds(id uuid.UUID) []string {
	var out []string
	for _, e := range n.log {
		if e.RunID == id {
			out = append(out, e.Kind)
		}
	}
	return out
}
func (n *node) Executor(_ context.Context, _ domain.Tx, id uuid.UUID) (string, bool, bool, error) {
	if r, ok := n.roles[id]; ok {
		return r, false, n.closed[id], nil
	}
	return "Attending physician", false, n.closed[id], nil
}

func as(name string) context.Context {
	return domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: name})
}

func TestPublishLaunchAnswerFulfil(t *testing.T) {
	net := network("node-a", "node-b", "node-c")
	a, b, c := net["node-a"], net["node-b"], net["node-c"]
	ctx := as("Dr. Rahmani")

	w, err := a.svc.CreateDraft(ctx)
	if err != nil || w.Code != "WF-001" || w.Status != workflow.StatusDraft {
		t.Fatalf("draft: %+v %v", w, err)
	}
	w.Title, w.Danger, w.ResponseMinutes = "Blood transfer request", "critical", 10
	w.Fields = []workflow.Field{
		{ID: "blood", Label: "Blood type", Type: "select", Required: true, Options: []string{"O−", "A+"}},
		{ID: "units", Label: "Units", Type: "number", Required: true},
	}
	bad := w
	bad.Banner, bad.Danger = true, "low"
	if _, err := a.svc.Save(ctx, w.ID, nil, bad); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("banner on a low workflow: want validation, got %v", err)
	}
	stale := int(w.Version) + 5
	if _, err := a.svc.Save(ctx, w.ID, &stale, w); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale If-Match: want conflict, got %v", err)
	}
	if w, err = a.svc.Save(ctx, w.ID, nil, w); err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.Execute(ctx, w.ID, map[string]string{"blood": "O−", "units": "4"}, nil); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("launching a draft: want validation, got %v", err)
	}
	if w, err = a.svc.Publish(ctx, w.ID); err != nil || w.PublishedVersion != 1 || w.Status != workflow.StatusActive {
		t.Fatalf("publish: %+v %v", w, err)
	}
	deliver(t, net, a)
	got, ok := b.wfs[w.ID]
	if !ok || got.Own() || got.Title != "Blood transfer request" || *got.OriginPeerID != b.peers[0].ID {
		t.Fatalf("node-b copy: %+v", got)
	}
	if _, err := b.svc.Save(ctx, w.ID, nil, got); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("editing a peer's workflow: want forbidden, got %v", err)
	}

	if _, err := a.svc.Execute(ctx, w.ID, map[string]string{"blood": "B+", "units": "x"}, nil); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("bad values: want validation, got %v", err)
	}
	bOnA := a.peerBy(func(p workflow.Peer) bool { return p.NodeID == "node-b" })[0].ID
	run, err := a.svc.Execute(ctx, w.ID, map[string]string{"blood": "O−", "units": "4"}, []uuid.UUID{bOnA})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != workflow.RunPending || !run.DueAt.Equal(now.Add(10*time.Minute)) || run.Detail != "Blood type: O− · Units: 4" {
		t.Fatalf("run: %+v", run)
	}
	deliver(t, net, a)
	in, ok := b.runs[run.ID]
	if !ok || in.Outgoing || in.Status != workflow.RunPending || len(b.notices) != 1 {
		t.Fatalf("node-b incoming: %+v notices=%d", in, len(b.notices))
	}
	if _, ok := c.runs[run.ID]; ok {
		t.Fatal("node-c was not a target")
	}

	if _, err := b.svc.Respond(ctx, run.ID, workflow.RunDeclined, " "); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("decline without a reason: want validation, got %v", err)
	}
	if _, err := a.svc.Respond(ctx, run.ID, workflow.RunAccepted, ""); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("requester answering its own run: want conflict, got %v", err)
	}
	if _, err := b.svc.Respond(as("Leila Benali"), run.ID, workflow.RunAccepted, "2 units ready"); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, b)
	if s := a.runs[run.ID].Status; s != workflow.RunAccepted {
		t.Fatalf("requester status %s, want accepted", s)
	}
	if last := a.notices[len(a.notices)-1]; last.StaffID == nil || last.Title != "CHU node-b accepted: Blood transfer request" {
		t.Fatalf("requester notice: %+v", last)
	}

	if _, err := b.svc.Fulfil(ctx, run.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("target fulfilling: want forbidden, got %v", err)
	}
	if _, err := a.svc.Fulfil(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, a)
	if s := b.runs[run.ID].Status; s != workflow.RunFulfilled {
		t.Fatalf("target status %s, want fulfilled", s)
	}
	if d := b.resp[run.ID][b.self.ID].Decision; d != workflow.RunFulfilled {
		t.Fatalf("target response %s, want fulfilled", d)
	}
}

func TestAllTargetsDecline(t *testing.T) {
	net := network("node-a", "node-b", "node-c")
	a := net["node-a"]
	ctx := as("Dr. Rahmani")
	w, _ := a.svc.CreateDraft(ctx)
	if _, err := a.svc.Publish(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	run, err := a.svc.Execute(ctx, w.ID, map[string]string{"mrn": "0042-7781"}, nil)
	if err != nil || len(run.ToPeerIDs) != 2 {
		t.Fatalf("run to every peer: %+v %v", run, err)
	}
	deliver(t, net, a)
	for _, id := range []string{"node-b", "node-c"} {
		if _, err := net[id].svc.Respond(ctx, run.ID, workflow.RunDeclined, "No ICU bed"); err != nil {
			t.Fatal(err)
		}
		if s := a.runs[run.ID].Status; s != workflow.RunPending {
			t.Fatalf("after %s declined: %s before delivery", id, s)
		}
		deliver(t, net, net[id])
	}
	if s := a.runs[run.ID].Status; s != workflow.RunDeclined {
		t.Fatalf("every target declined: status %s", s)
	}
}

func TestArchiveReachesPeers(t *testing.T) {
	net := network("node-a", "node-b")
	a, b := net["node-a"], net["node-b"]
	ctx := as("Dr. Rahmani")
	w, _ := a.svc.CreateDraft(ctx)
	if _, err := a.svc.SetStatus(ctx, w.ID, workflow.StatusActive); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("activating a never-published draft: want validation, got %v", err)
	}
	if _, err := a.svc.Publish(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.SetStatus(ctx, w.ID, workflow.StatusArchived); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, a)
	if s := b.wfs[w.ID].Status; s != workflow.StatusArchived {
		t.Fatalf("peer copy status %s, want archived", s)
	}
}

func TestForwardedDefinitionCannotOverwrite(t *testing.T) {
	net := network("node-a", "node-b", "node-c")
	a, c := net["node-a"], net["node-c"]
	ctx := as("Dr. Rahmani")
	w, _ := a.svc.CreateDraft(ctx)
	if _, err := a.svc.Publish(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, a)
	forged, _ := json.Marshal(map[string]any{
		"run": map[string]any{"id": uuid.New(), "to": []string{"node-c"}, "title": "x", "danger": "low",
			"values": map[string]string{}, "dueAt": now.Add(time.Hour), "createdAt": now},
		"workflow": map[string]any{"id": w.ID, "node": "node-a", "code": w.Code, "title": "Hijacked", "danger": "low",
			"resourceType": "bed", "maxResponders": 3, "responseMinutes": 60, "status": "active",
			"publishedVersion": 99, "updatedAt": now},
	})
	if err := c.svc.Apply(context.Background(), "tx", "node-b", workflow.EventRunCreated, forged); err != nil {
		t.Fatal(err)
	}
	if got := c.wfs[w.ID]; got.Title == "Hijacked" || got.PublishedVersion != 1 {
		t.Fatalf("node-b overwrote node-a's workflow on node-c: %+v", got)
	}
}

func launchable(t *testing.T, n *node, edit func(*workflow.Workflow)) workflow.Workflow {
	t.Helper()
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Dr. Haddad", Admin: true})
	w, _ := n.svc.CreateDraft(ctx)
	edit(&w)
	w, err := n.svc.Save(ctx, w.ID, nil, w)
	if err != nil {
		t.Fatal(err)
	}
	if w, err = n.svc.Publish(ctx, w.ID); err != nil {
		t.Fatal(err)
	}
	n.sent = nil
	return w
}

func TestExecutorsOnly(t *testing.T) {
	net := network("node-a", "node-b")
	a, b := net["node-a"], net["node-b"]
	w := launchable(t, a, func(w *workflow.Workflow) { w.Roles = []string{"Head of blood bank"} })
	nurse := domain.Actor{StaffID: uuid.New(), Name: "Rania Djebbar"}
	a.roles[nurse.StaffID] = "Nurse"
	vals := map[string]string{"mrn": "0042"}
	if _, err := a.svc.Execute(domain.WithActor(context.Background(), nurse), w.ID, vals, nil); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nurse launching a blood bank workflow: want forbidden, got %v", err)
	}
	banker := domain.Actor{StaffID: uuid.New(), Name: "Leila Benali"}
	a.roles[banker.StaffID] = "Head of blood bank"
	run, err := a.svc.Execute(domain.WithActor(context.Background(), banker), w.ID, vals, nil)
	if err != nil {
		t.Fatal(err)
	}
	deliver(t, net, a)
	other := domain.Actor{StaffID: uuid.New(), Name: "Karim Meziane"}
	b.roles[other.StaffID] = "Biomedical engineer"
	if _, err := b.svc.Respond(domain.WithActor(context.Background(), other), run.ID, workflow.RunAccepted, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("answering without the role: want forbidden, got %v", err)
	}
	bBanker := domain.Actor{StaffID: uuid.New(), Name: "Head of blood bank, B"}
	b.roles[bBanker.StaffID] = "Head of blood bank"
	if _, err := b.svc.Respond(domain.WithActor(context.Background(), bBanker), run.ID, workflow.RunAccepted, ""); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, b)
	if _, err := a.svc.Fulfil(domain.WithActor(context.Background(), nurse), run.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nurse fulfilling a blood bank run: want forbidden, got %v", err)
	}
	if _, err := a.svc.Fulfil(domain.WithActor(context.Background(), banker), run.ID); err != nil {
		t.Fatal(err)
	}
}

func TestNearestFirstAsksNextOnDecline(t *testing.T) {
	net := network("node-a", "node-b", "node-c", "node-d")
	a := net["node-a"]
	w := launchable(t, a, func(w *workflow.Workflow) { w.MaxResponders = 1 })
	run, err := a.svc.Execute(as("Dr. Rahmani"), w.ID, map[string]string{"mrn": "0042"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.ToPeerIDs) != 1 || len(run.WaitingPeerIDs) != 2 || !slices.Equal(a.sent[0].To, []string{"node-b"}) {
		t.Fatalf("nearest first with 1 responder: asked %v, waiting %v, sent to %v", run.ToPeerIDs, run.WaitingPeerIDs, a.sent[0].To)
	}
	deliver(t, net, a)
	if _, err := net["node-b"].svc.Respond(as("x"), run.ID, workflow.RunDeclined, "No unit"); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, net["node-b"])
	if s := a.runs[run.ID].Status; s != workflow.RunPending {
		t.Fatalf("after the nearest declined: %s, want pending while node-c is asked", s)
	}
	deliver(t, net, a)
	if _, ok := net["node-c"].runs[run.ID]; !ok {
		t.Fatal("node-c was not asked after node-b declined")
	}
	if _, ok := net["node-d"].runs[run.ID]; ok {
		t.Fatal("node-d asked before node-c answered")
	}
}

func TestFirstNToAcceptCancelsTheRest(t *testing.T) {
	net := network("node-a", "node-b", "node-c")
	a := net["node-a"]
	w := launchable(t, a, func(w *workflow.Workflow) { w.MaxResponders, w.NearestFirst = 1, false })
	run, err := a.svc.Execute(as("Dr. Rahmani"), w.ID, map[string]string{"mrn": "0042"}, nil)
	if err != nil || len(run.ToPeerIDs) != 2 {
		t.Fatalf("all at once: %+v %v", run, err)
	}
	deliver(t, net, a)
	if _, err := net["node-b"].svc.Respond(as("x"), run.ID, workflow.RunAccepted, ""); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, net["node-b"])
	deliver(t, net, a)
	if s := net["node-c"].runs[run.ID].Status; s != workflow.RunCancelled {
		t.Fatalf("node-c after the first accept: %s, want cancelled", s)
	}
	if s := a.runs[run.ID].Status; s != workflow.RunAccepted {
		t.Fatalf("requester: %s", s)
	}
}

func TestClosedDepartmentDoesNotAccept(t *testing.T) {
	net := network("node-a")
	a := net["node-a"]
	w := launchable(t, a, func(w *workflow.Workflow) {
		w.Scope = workflow.ScopeInternal
		w.Fields = []workflow.Field{{ID: "mrn", Label: "MRN", Type: "text", Required: true}}
	})
	closed := domain.Actor{StaffID: uuid.New(), Name: "ICU nurse"}
	a.closed[closed.StaffID] = true
	ctx := domain.WithActor(context.Background(), closed)

	run, err := a.svc.Execute(ctx, w.ID, map[string]string{"mrn": "0042"}, nil)
	if err != nil {
		t.Fatalf("a closed department still asks for help: %v", err)
	}
	if _, err := a.svc.Respond(ctx, run.ID, workflow.RunAccepted, ""); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("accepting from a closed department = %v, want a validation error", err)
	}
	if s := a.runs[run.ID].Status; s != workflow.RunPending {
		t.Fatalf("the request stays open for others, got %s", s)
	}
	if _, err := a.svc.Respond(as("Samira Ouali"), run.ID, workflow.RunAccepted, ""); err != nil {
		t.Fatalf("an open department accepts: %v", err)
	}
}

func TestInternalRunWithSteps(t *testing.T) {
	net := network("node-a", "node-b")
	a := net["node-a"]
	row := uuid.New()
	w := launchable(t, a, func(w *workflow.Workflow) {
		w.Scope = workflow.ScopeInternal
		w.Fields = []workflow.Field{{ID: "mrn", Label: "MRN", Type: "text", Required: true}}
		w.Actions = []workflow.Action{
			{ID: "s1", On: workflow.OnLaunch, Kind: workflow.StepNotify, Message: "New request for {{mrn}}"},
			{ID: "s2", On: workflow.OnAccept, Kind: workflow.StepPatient, Op: "ward", Value: "ICU"},
			{ID: "s3", On: workflow.OnFulfil, Kind: workflow.StepRow, Table: "resources", Field: "status", Row: row.String(), Value: "ready"},
		}
	})
	run, err := a.svc.Execute(as("Dr. Rahmani"), w.ID, map[string]string{"mrn": "0042"}, nil)
	if err != nil || !run.Internal || len(run.ToPeerIDs) != 0 || len(a.sent) != 0 {
		t.Fatalf("internal launch: %+v sent=%v err=%v", run, a.sent, err)
	}
	if len(a.steps) != 1 || a.steps[0].Message != "New request for 0042" {
		t.Fatalf("launch step: %+v", a.steps)
	}
	if _, err := a.svc.Respond(as("Samira Ouali"), run.ID, workflow.RunAccepted, "Bed 4 ready"); err != nil {
		t.Fatal(err)
	}
	if s := a.runs[run.ID].Status; s != workflow.RunAccepted || len(a.steps) != 2 || a.steps[1].Patient != "0042" {
		t.Fatalf("after the internal accept: %s steps %+v", s, a.steps)
	}
	if _, err := a.svc.Respond(as("Samira Ouali"), run.ID, workflow.RunAccepted, ""); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("answering twice: want conflict, got %v", err)
	}
	if _, err := a.svc.Fulfil(as("Dr. Rahmani"), run.ID); err != nil {
		t.Fatal(err)
	}
	if len(a.steps) != 3 || a.steps[2].Row != row.String() {
		t.Fatalf("fulfil step on its fixed row: %+v", a.steps)
	}
	want := []string{"launched", "sent", "action", "accepted", "action", "fulfilled", "action"}
	if got := a.kinds(run.ID); !slices.Equal(got, want) {
		t.Fatalf("log %v, want %v", got, want)
	}
}

func TestFailingStepRejectsTheAnswer(t *testing.T) {
	net := network("node-a")
	a := net["node-a"]
	w := launchable(t, a, func(w *workflow.Workflow) {
		w.Scope = workflow.ScopeInternal
		w.Actions = []workflow.Action{{ID: "s1", On: workflow.OnAccept, Kind: workflow.StepResource, Resource: "BLO-1", Op: "decrease", Value: "fail"}}
	})
	run, err := a.svc.Execute(as("x"), w.ID, map[string]string{"mrn": "1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.Respond(as("x"), run.ID, workflow.RunAccepted, ""); err == nil {
		t.Fatal("a failing accept step must fail the answer")
	}
}

func TestPeerWorkflowStepsLimitedAndLogged(t *testing.T) {
	net := network("node-a", "node-b")
	a, b := net["node-a"], net["node-b"]
	w := launchable(t, a, func(w *workflow.Workflow) {
		w.Actions = []workflow.Action{
			{ID: "take", On: workflow.OnAccept, Kind: workflow.StepResource, Resource: "BLO-1", Op: "decrease", Value: "{{mrn}}"},
			{ID: "poke", On: workflow.OnAccept, Kind: workflow.StepRow, Table: "patients", Field: "ward", Row: uuid.New().String(), Value: "y"},
		}
	})
	run, err := a.svc.Execute(as("x"), w.ID, map[string]string{"mrn": "4"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	deliver(t, net, a)
	if _, err := b.svc.Respond(as("Leila"), run.ID, workflow.RunAccepted, ""); err != nil {
		t.Fatal(err)
	}
	if len(b.steps) != 1 || b.steps[0].ID != "take" || b.steps[0].Value != "4" {
		t.Fatalf("node-b ran %+v; want only the resource step", b.steps)
	}
	if got := b.kinds(run.ID); !slices.Contains(got, "action_skipped") || !slices.Contains(got, "received") {
		t.Fatalf("node-b log %v", got)
	}
	deliver(t, net, b) // run.received + run.responded
	if got := a.kinds(run.ID); !slices.Contains(got, "delivered") || !slices.Contains(got, "accepted") {
		t.Fatalf("node-a log %v", got)
	}
}

func TestRowStepsGuarded(t *testing.T) {
	a := network("node-a")["node-a"]
	ctx := as("Dr. Rahmani") // not an administrator
	w, _ := a.svc.CreateDraft(ctx)
	w.Actions = []workflow.Action{{ID: "r", On: workflow.OnLaunch, Kind: workflow.StepRow, Table: "resources", Field: "location", Row: uuid.New().String(), Value: "x"}}
	if _, err := a.svc.Save(ctx, w.ID, nil, w); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("row step by a non-admin: want forbidden, got %v", err)
	}
	admin := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Admin", Admin: true})
	w.Actions[0].Row = "{{mrn}}"
	if _, err := a.svc.Save(admin, w.ID, nil, w); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("row id from a run field: want validation, got %v", err)
	}
}
