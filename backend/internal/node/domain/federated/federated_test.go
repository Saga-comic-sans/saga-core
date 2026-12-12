package federated_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/federated"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// clock is shared by the whole simulated network so deadlines can be crossed.
type clock struct{ t time.Time }

func (c *clock) Now() time.Time { return c.t }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

// trainer stands in for the Python trainer: deterministic results by command.
type trainer struct {
	down  bool
	fail  map[string]bool // commands that fail
	calls []string
}

func blob(kind string, extra string) string {
	format := "saga.mlp/v1"
	if kind == federated.KindForest {
		format = "saga.forest/v1"
	}
	return fmt.Sprintf(`{"format":%q,"task":"critical_risk","x":%q}`, format, extra)
}

func (tr *trainer) Run(_ context.Context, job federated.Job) (federated.Result, error) {
	tr.calls = append(tr.calls, job.Command)
	if tr.down {
		return federated.Result{}, federated.ErrTrainerUnavailable
	}
	if tr.fail[job.Command] {
		return federated.Result{Output: []byte(`{"ok":false,"error":"boom"}`), ExitCode: 1}, nil
	}
	var out string
	switch job.Command {
	case federated.CmdInfo:
		out = `{"ok":true,"trainer_version":"test-1","tasks":["critical_risk"],"model_kinds":["mlp","random_forest"]}`
	case federated.CmdTrain:
		if _, ok := job.Files["train.csv"]; !ok {
			return federated.Result{}, errors.New("train.csv missing")
		}
		out = `{"ok":true,"model":` + blob(job.ModelKind, job.Origin) + `,"n_samples":3,"metrics":{"holdout_auc":0.7,"test_auc":0.66}}`
	case federated.CmdAggregate:
		ups, _ := job.Inputs["updates"].([]map[string]any)
		out = `{"ok":true,"model":` + blob(job.ModelKind, fmt.Sprintf("agg-%d", len(ups))) + `}`
	case federated.CmdEvaluate:
		out = `{"ok":true,"metrics":{"auc":0.8,"test_auc":0.78}}`
	case federated.CmdPredict:
		rows, err := csv.NewReader(bytes.NewReader(job.Files["predict.csv"])).ReadAll()
		if err != nil {
			return federated.Result{}, err
		}
		var preds []string
		for _, r := range rows[1:] {
			preds = append(preds, fmt.Sprintf(`{"row_id":%q,"score":0.42}`, r[0]))
		}
		out = `{"ok":true,"predictions":[` + strings.Join(preds, ",") + `]}`
	default:
		return federated.Result{}, fmt.Errorf("unknown command %q", job.Command)
	}
	return federated.Result{Output: []byte(out)}, nil
}

type session struct {
	federated.Session
	parts   map[uuid.UUID]federated.Participant
	models  map[int]federated.Model
	updates map[int]map[uuid.UUID]federated.Update
}

// node is one hospital: an in-memory Repo plus what the service sent out.
type node struct {
	self     federated.Peer
	peers    []federated.Peer // every hospital, self included, with this node's local ids
	caps     map[uuid.UUID][]federated.Capability
	samples  map[string]int // split -> rows
	patients []federated.PatientFeatures
	pending  []federated.PendingRun
	runs     map[uuid.UUID]string // run id -> title
	sessions map[uuid.UUID]*session
	jobs     []federated.JobRecord
	preds    map[uuid.UUID]federated.Prediction
	log      []federated.LogEntry
	sent     []domain.PeerEvent
	notices  []domain.Notice
	audits   []domain.AuditEntry
	trainer  *trainer
	svc      *federated.Service
}

func network(c *clock, nodeIDs ...string) map[string]*node {
	out := map[string]*node{}
	for _, me := range nodeIDs {
		n := &node{
			caps: map[uuid.UUID][]federated.Capability{}, samples: map[string]int{"train": 3, "holdout": 2, "network_test": 2},
			runs: map[uuid.UUID]string{}, sessions: map[uuid.UUID]*session{}, preds: map[uuid.UUID]federated.Prediction{},
			trainer: &trainer{fail: map[string]bool{}},
		}
		for _, id := range nodeIDs {
			p := federated.Peer{ID: uuid.New(), NodeID: id, Name: "CHU " + id, IsSelf: id == me}
			n.peers = append(n.peers, p)
			if p.IsSelf {
				n.self = p
			}
		}
		hr := 120.0
		n.patients = []federated.PatientFeatures{
			{PatientID: uuid.New(), Age: 70, Sex: "M", Department: "icu", HeartRate: &hr},
			{PatientID: uuid.New(), Age: 30, Sex: "F", Department: "maternity"},
		}
		n.svc = federated.NewService(federated.Deps{
			Tx: n, Repo: n, Audit: n, Events: n, Publish: n, Notifier: n, Clock: c, IDs: newIDs{}, Trainer: n.trainer,
			Config: federated.Config{Node: me, RoundTimeout: time.Minute},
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
				t.Fatalf("%s applying %s from %s: %v", id, e.Type, from.self.NodeID, err)
			}
		}
	}
}

// settle ticks and delivers on every node until nothing more is sent.
func settle(t *testing.T, net map[string]*node, order ...string) {
	t.Helper()
	for range 20 {
		busy := false
		for _, id := range order {
			if err := net[id].svc.Tick(context.Background()); err != nil {
				t.Fatalf("%s tick: %v", id, err)
			}
		}
		for _, id := range order {
			if len(net[id].sent) > 0 {
				busy = true
				deliver(t, net, net[id])
			}
		}
		if !busy {
			return
		}
	}
	t.Fatal("network did not settle")
}

// launch makes node coordinator of a training run answered by accepted.
func launch(net map[string]*node, coord string, kind, rounds string, accepted ...string) uuid.UUID {
	id := uuid.New()
	c := net[coord]
	pr := federated.PendingRun{
		RunID: id, Title: "Federated training: critical risk", Task: federated.TaskCriticalRisk,
		Values: map[string]string{"model_kind": kind, "rounds": rounds}, Status: "accepted", DueAt: time.Now().Add(time.Hour),
		Asked: len(net) - 1, Answered: len(net) - 1, MaxResponders: 3,
	}
	for _, a := range accepted {
		p, _ := c.PeerByNode(context.Background(), nil, a)
		pr.Accepted = append(pr.Accepted, p)
	}
	c.pending = append(c.pending, pr)
	for _, n := range net {
		n.runs[id] = pr.Title
	}
	return id
}

func TestFedAvgAcrossThreeHospitals(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b", "node-c")
	settle(t, net, "node-a", "node-b", "node-c") // trainers checked, capabilities exchanged
	for _, n := range net {
		caps, _ := n.Capabilities(context.Background(), nil)
		if len(caps) != 6 {
			t.Fatalf("%s knows %d capabilities, want 3 hospitals x 2 kinds", n.self.NodeID, len(caps))
		}
	}

	id := launch(net, "node-a", federated.KindMLP, "3", "node-b", "node-c")
	settle(t, net, "node-a", "node-b", "node-c")

	for _, n := range net {
		s := n.sessions[id]
		if s == nil {
			t.Fatalf("%s has no session", n.self.NodeID)
		}
		if s.Status != federated.StatusCompleted || s.CurrentRound != 3 || !s.LocalDone {
			t.Fatalf("%s: status %s round %d done %v", n.self.NodeID, s.Status, s.CurrentRound, s.LocalDone)
		}
		if s.Comparison.FederatedTestAUC == nil || *s.Comparison.FederatedTestAUC != 0.78 || s.Comparison.AloneTestAUC == nil {
			t.Fatalf("%s comparison %+v", n.self.NodeID, s.Comparison)
		}
		if s.Comparison.Predicted != 2 || len(n.preds) != 2 || s.Comparison.Error != "" {
			t.Fatalf("%s predicted %d (%d stored), error %q", n.self.NodeID, s.Comparison.Predicted, len(n.preds), s.Comparison.Error)
		}
		if len(n.notices) != 1 || n.notices[0].Href != "/federated/"+id.String() {
			t.Fatalf("%s notices %+v", n.self.NodeID, n.notices)
		}
		final := 0
		for _, m := range s.models {
			if m.IsFinal {
				final++
			}
		}
		if final != 1 {
			t.Fatalf("%s has %d final models", n.self.NodeID, final)
		}
	}
	a := net["node-a"].sessions[id]
	if len(a.models) != 3 || a.Protocol != federated.ProtocolFedAvg {
		t.Fatalf("coordinator has %d models, protocol %s", len(a.models), a.Protocol)
	}
	for r, ups := range a.updates {
		if len(ups) != 3 {
			t.Fatalf("round %d: %d updates", r, len(ups))
		}
		for _, u := range ups {
			if u.Blob != nil {
				t.Fatalf("round %d: update blob kept after aggregation", r)
			}
		}
	}
	if m := a.models[3].Metrics; m["contributors"] != 3 || m["n_samples"] != 9 || math.Abs(m["holdout_auc"].(float64)-0.7) > 1e-9 {
		t.Fatalf("round metrics %+v", m)
	}
	// the alone model trains with the same total effort as the federation
	if got := countOf(net["node-b"].trainer.calls, federated.CmdTrain); got != 4 {
		t.Fatalf("node-b ran %d train jobs, want 3 rounds + 1 alone", got)
	}
	if got := countOf(net["node-a"].trainer.calls, federated.CmdAggregate); got != 3 {
		t.Fatalf("node-a ran %d aggregations, want 3", got)
	}
}

func countOf(list []string, v string) int {
	n := 0
	for _, x := range list {
		if x == v {
			n++
		}
	}
	return n
}

func TestForestIsOneRoundEnsemble(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b")
	id := launch(net, "node-a", federated.KindForest, "10", "node-b")
	settle(t, net, "node-a", "node-b")
	for _, n := range net {
		s := n.sessions[id]
		if s.Status != federated.StatusCompleted || s.Rounds != 1 || s.Protocol != federated.ProtocolMerge {
			t.Fatalf("%s: %s, %d rounds, %s", n.self.NodeID, s.Status, s.Rounds, s.Protocol)
		}
	}
}

func TestNobodyAccepted(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b")
	settle(t, net, "node-a", "node-b")
	id := launch(net, "node-a", federated.KindMLP, "2")
	settle(t, net, "node-a", "node-b")
	s := net["node-a"].sessions[id]
	if s.Status != federated.StatusFailed || s.FailureReason != federated.FailNotEnoughParticipants {
		t.Fatalf("session %s %s", s.Status, s.FailureReason)
	}
	if net["node-b"].sessions[id] != nil {
		t.Fatal("node-b got a session nobody asked it to join")
	}
}

func TestWaitsForAnswersBeforeStarting(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b", "node-c")
	id := launch(net, "node-a", federated.KindMLP, "2", "node-b")
	net["node-a"].pending[0].Answered = 1
	net["node-a"].pending[0].DueAt = c.t.Add(time.Minute)
	if err := net["node-a"].svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if net["node-a"].sessions[id] != nil {
		t.Fatal("started while node-c could still answer")
	}
	c.t = c.t.Add(2 * time.Minute)
	if err := net["node-a"].svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := net["node-a"].sessions[id]; s == nil || len(s.parts) != 2 {
		t.Fatal("not started at the answer deadline with the hospitals that accepted")
	}
}

func TestRoundDeadline(t *testing.T) {
	t.Run("aggregates at the deadline with enough updates", func(t *testing.T) {
		c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
		net := network(c, "node-a", "node-b", "node-c")
		net["node-c"].trainer.down = true
		id := launch(net, "node-a", federated.KindMLP, "1", "node-b", "node-c")
		settle(t, net, "node-a", "node-b", "node-c")
		if s := net["node-a"].sessions[id]; s.Status != federated.StatusTraining {
			t.Fatalf("closed before the deadline with 2 of 3 updates: %s", s.Status)
		}
		c.t = c.t.Add(2 * time.Minute)
		settle(t, net, "node-a", "node-b", "node-c")
		if s := net["node-a"].sessions[id]; s.Status != federated.StatusCompleted || s.Retried {
			t.Fatalf("with 2 of 3 updates at the deadline: %s %s retried %v", s.Status, s.FailureReason, s.Retried)
		}
	})
	t.Run("waits once more when too few updates", func(t *testing.T) {
		c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
		net := network(c, "node-a", "node-b", "node-c")
		net["node-b"].trainer.down = true
		net["node-c"].trainer.down = true
		id := launch(net, "node-a", federated.KindMLP, "1", "node-b", "node-c")
		settle(t, net, "node-a", "node-b", "node-c")
		c.t = c.t.Add(2 * time.Minute)
		settle(t, net, "node-a", "node-b", "node-c")
		if s := net["node-a"].sessions[id]; !s.Retried || s.Status != federated.StatusTraining {
			t.Fatalf("first deadline: retried %v status %s", s.Retried, s.Status)
		}
	})
	t.Run("fails with too few updates and tells the participants", func(t *testing.T) {
		c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
		net := network(c, "node-a", "node-b", "node-c")
		net["node-b"].trainer.down = true
		net["node-c"].trainer.down = true
		id := launch(net, "node-a", federated.KindMLP, "1", "node-b", "node-c")
		settle(t, net, "node-a", "node-b", "node-c")
		for range 2 {
			c.t = c.t.Add(2 * time.Minute)
			settle(t, net, "node-a", "node-b", "node-c")
		}
		for _, n := range net {
			if s := n.sessions[id]; s.Status != federated.StatusFailed || s.FailureReason != federated.FailNotEnoughUpdates {
				t.Fatalf("%s: %s %s", n.self.NodeID, s.Status, s.FailureReason)
			}
		}
	})
}

func TestAggregationFailureFailsSession(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b")
	net["node-a"].trainer.fail[federated.CmdAggregate] = true
	id := launch(net, "node-a", federated.KindMLP, "2", "node-b")
	settle(t, net, "node-a", "node-b")
	for _, n := range net {
		if s := n.sessions[id]; s.Status != federated.StatusFailed || s.FailureReason != federated.FailTrainer {
			t.Fatalf("%s: %s %s", n.self.NodeID, s.Status, s.FailureReason)
		}
	}
}

func TestApplyRejects(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b", "node-c")
	id := launch(net, "node-a", federated.KindMLP, "3", "node-b")
	if err := net["node-a"].svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, net["node-a"])
	ctx := context.Background()
	update := func(model string) []byte {
		return []byte(fmt.Sprintf(`{"runId":%q,"round":1,"model":%s,"nSamples":10}`, id, model))
	}
	cases := []struct {
		name, node, from, typ string
		data                  []byte
		want                  error
	}{
		{"update from a hospital outside the session", "node-a", "node-c", federated.EventUpdate, update(blob("mlp", "c")), domain.ErrForbidden},
		{"update with an unknown model format", "node-a", "node-b", federated.EventUpdate, update(`{"format":"pickle","task":"critical_risk"}`), domain.ErrValidation},
		{"update for another task", "node-a", "node-b", federated.EventUpdate, update(`{"format":"saga.mlp/v1","task":"other"}`), domain.ErrValidation},
		{"oversized update", "node-a", "node-b", federated.EventUpdate,
			update(`{"format":"saga.mlp/v1","task":"critical_risk","pad":"` + strings.Repeat("x", federated.MaxBlobBytes) + `"}`), domain.ErrValidation},
		{"round from a hospital that does not coordinate", "node-b", "node-c", federated.EventRound,
			[]byte(fmt.Sprintf(`{"runId":%q,"round":2,"globalModel":null,"deadline":"2026-12-12T10:00:00Z"}`, id)), domain.ErrForbidden},
		{"update sent to a participant", "node-b", "node-a", federated.EventUpdate, update(blob("mlp", "a")), domain.ErrForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := net[tc.node].svc.Apply(ctx, "tx", tc.from, tc.typ, tc.data)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
	t.Run("session start before the run arrived is retried", func(t *testing.T) {
		other := uuid.New()
		data := []byte(fmt.Sprintf(`{"runId":%q,"task":"critical_risk","modelKind":"mlp","protocol":"fedavg","rounds":1,"minParticipants":2,"roundTimeoutS":60,"trainerVersion":"x","participants":["node-a","node-c"]}`, other))
		if err := net["node-c"].svc.Apply(ctx, "tx", "node-a", federated.EventStarted, data); err == nil {
			t.Fatal("stored a session for a run this node has not received")
		}
	})
}

func TestCancel(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b")
	id := launch(net, "node-a", federated.KindMLP, "5", "node-b")
	if err := net["node-a"].svc.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	deliver(t, net, net["node-a"])
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Dr. Test"})
	if _, err := net["node-b"].svc.Cancel(ctx, id); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("participant cancel: %v", err)
	}
	s, err := net["node-a"].svc.Cancel(ctx, id)
	if err != nil || s.Status != federated.StatusFailed || s.FailureReason != federated.FailCancelled {
		t.Fatalf("cancel: %v %s %s", err, s.Status, s.FailureReason)
	}
	deliver(t, net, net["node-a"])
	if s := net["node-b"].sessions[id]; s.Status != federated.StatusFailed {
		t.Fatalf("participant still %s", s.Status)
	}
	if _, err := net["node-a"].svc.Cancel(ctx, id); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second cancel: %v", err)
	}
	if _, err := net["node-a"].svc.Cancel(context.Background(), id); err == nil {
		t.Fatal("cancel without a signed-in actor")
	}
}

func TestTrainerDownWithdrawsCapabilities(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	net := network(c, "node-a", "node-b")
	net["node-b"].trainer.down = true
	settle(t, net, "node-a", "node-b")
	if info := net["node-b"].svc.Info(); info.Available || info.Error == "" {
		t.Fatalf("node-b trainer info %+v", info)
	}
	caps, _ := net["node-a"].Capabilities(context.Background(), nil)
	for _, cp := range caps {
		if cp.Node == "node-b" {
			t.Fatalf("node-a lists node-b as able to train: %+v", cp)
		}
	}
	net["node-b"].trainer.down = false
	c.t = c.t.Add(2 * time.Minute)
	settle(t, net, "node-a", "node-b")
	caps, _ = net["node-a"].Capabilities(context.Background(), nil)
	if n := len(caps); n != 4 {
		t.Fatalf("after node-b's trainer came back node-a knows %d capabilities, want 4", n)
	}
}

// --- in-memory Repo and the other ports ---

func (n *node) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, "tx")
}
func (n *node) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	n.audits = append(n.audits, e)
	return nil
}
func (n *node) Publish(context.Context, domain.Tx, domain.Event) error { return nil }
func (n *node) Notify(_ context.Context, _ domain.Tx, x domain.Notice) error {
	n.notices = append(n.notices, x)
	return nil
}
func (n *node) Emit(_ context.Context, _ domain.Tx, e domain.PeerEvent) (domain.EmittedEvent, error) {
	n.sent = append(n.sent, e)
	return domain.EmittedEvent{}, nil
}

func (n *node) peer(id uuid.UUID) federated.Peer {
	for _, p := range n.peers {
		if p.ID == id {
			return p
		}
	}
	return federated.Peer{}
}

func (n *node) Self(context.Context, domain.Tx) (federated.Peer, error) { return n.self, nil }

func (n *node) PeerByNode(_ context.Context, _ domain.Tx, node string) (federated.Peer, error) {
	for _, p := range n.peers {
		if p.NodeID == node {
			return p, nil
		}
	}
	return federated.Peer{}, domain.ErrNotFound
}

func (n *node) ReplaceCapabilities(_ context.Context, _ domain.Tx, peerID uuid.UUID, caps []federated.Capability, at time.Time) error {
	for _, c := range n.caps[peerID] {
		if c.PublishedAt.After(at) {
			return nil
		}
	}
	n.caps[peerID] = caps
	return nil
}

func (n *node) Capabilities(context.Context, domain.Tx) ([]federated.Capability, error) {
	var out []federated.Capability
	for id, list := range n.caps {
		p := n.peer(id)
		for _, c := range list {
			c.Node, c.Hospital, c.Self = p.NodeID, p.Name, p.IsSelf
			out = append(out, c)
		}
	}
	return out, nil
}

func (n *node) SampleCount(_ context.Context, _ domain.Tx, _, split string) (int, error) {
	return n.samples[split], nil
}

func (n *node) Samples(_ context.Context, _ domain.Tx, _, split string) ([]federated.Sample, error) {
	out := make([]federated.Sample, n.samples[split])
	for i := range out {
		out[i] = federated.Sample{Age: 50, Sex: "F", Department: "icu", HeartRate: 90, SystolicBP: 120, SpO2: 97, Temperature: 37, RespRate: 16, Label: i%2 == 0}
	}
	return out, nil
}

func (n *node) PatientFeatures(context.Context, domain.Tx) ([]federated.PatientFeatures, error) {
	return n.patients, nil
}

func (n *node) PendingRuns(context.Context, domain.Tx) ([]federated.PendingRun, error) {
	var out []federated.PendingRun
	for _, r := range n.pending {
		if n.sessions[r.RunID] == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (n *node) RunExists(_ context.Context, _ domain.Tx, id uuid.UUID) (bool, error) {
	_, ok := n.runs[id]
	return ok, nil
}

func (n *node) InsertSession(_ context.Context, _ domain.Tx, s federated.Session) error {
	if n.sessions[s.ID] != nil {
		return nil
	}
	s.Version = 1
	n.sessions[s.ID] = &session{Session: s, parts: map[uuid.UUID]federated.Participant{}, models: map[int]federated.Model{},
		updates: map[int]map[uuid.UUID]federated.Update{}}
	return nil
}

func (n *node) Session(_ context.Context, _ domain.Tx, id uuid.UUID) (federated.Session, error) {
	s := n.sessions[id]
	if s == nil {
		return federated.Session{}, domain.ErrNotFound
	}
	out := s.Session
	out.Title = n.runs[id]
	coord := n.self
	if out.OriginPeerID != nil {
		coord = n.peer(*out.OriginPeerID)
	}
	out.Coordinator, out.CoordinatorNode = coord.Name, coord.NodeID
	return out, nil
}

func (n *node) SessionForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (federated.Session, error) {
	return n.Session(ctx, tx, id)
}

func (n *node) UpdateSession(_ context.Context, _ domain.Tx, s federated.Session) error {
	cur := n.sessions[s.ID]
	if cur == nil {
		return domain.ErrNotFound
	}
	if cur.Version != s.Version {
		return fmt.Errorf("session %s at version %d, written at %d: %w", s.ID, cur.Version, s.Version, domain.ErrConflict)
	}
	s.Version++
	cur.Session = s
	return nil
}

func (n *node) ListSessions(ctx context.Context, tx domain.Tx) ([]federated.Session, error) {
	var out []federated.Session
	for id := range n.sessions {
		s, _ := n.Session(ctx, tx, id)
		out = append(out, s)
	}
	return out, nil
}

func (n *node) WorkSessions(ctx context.Context, tx domain.Tx) ([]federated.Session, error) {
	var out []federated.Session
	for id, s := range n.sessions {
		if s.Status == federated.StatusTraining || (s.Status == federated.StatusCompleted && !s.LocalDone) {
			cur, _ := n.Session(ctx, tx, id)
			out = append(out, cur)
		}
	}
	return out, nil
}

func (n *node) UpsertParticipant(_ context.Context, _ domain.Tx, p federated.Participant) error {
	s := n.sessions[p.SessionID]
	if old, ok := s.parts[p.PeerID]; ok {
		if p.NSamples == nil {
			p.NSamples = old.NSamples
		}
		p.LastRound = max(p.LastRound, old.LastRound)
	}
	s.parts[p.PeerID] = p
	return nil
}

func (n *node) Participants(_ context.Context, _ domain.Tx, id uuid.UUID) ([]federated.Participant, error) {
	var out []federated.Participant
	for _, p := range n.sessions[id].parts {
		peer := n.peer(p.PeerID)
		p.Node, p.Name, p.Self = peer.NodeID, peer.Name, peer.IsSelf
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b federated.Participant) int { return strings.Compare(a.Node, b.Node) })
	return out, nil
}

func (n *node) InsertModel(_ context.Context, _ domain.Tx, m federated.Model) error {
	s := n.sessions[m.SessionID]
	if _, ok := s.models[m.Round]; !ok {
		s.models[m.Round] = m
	}
	return nil
}

func (n *node) ModelForRound(_ context.Context, _ domain.Tx, id uuid.UUID, round int) (federated.Model, error) {
	m, ok := n.sessions[id].models[round]
	if !ok {
		return federated.Model{}, domain.ErrNotFound
	}
	return m, nil
}

func (n *node) FinalModel(_ context.Context, _ domain.Tx, id uuid.UUID) (federated.Model, error) {
	for _, m := range n.sessions[id].models {
		if m.IsFinal {
			return m, nil
		}
	}
	return federated.Model{}, domain.ErrNotFound
}

func (n *node) ModelHistory(_ context.Context, _ domain.Tx, id uuid.UUID) ([]federated.Model, error) {
	var out []federated.Model
	for _, m := range n.sessions[id].models {
		m.Blob = nil
		out = append(out, m)
	}
	return out, nil
}

func (n *node) InsertUpdate(_ context.Context, _ domain.Tx, u federated.Update) (bool, error) {
	s := n.sessions[u.SessionID]
	if s.updates[u.Round] == nil {
		s.updates[u.Round] = map[uuid.UUID]federated.Update{}
	}
	if _, ok := s.updates[u.Round][u.PeerID]; ok {
		return false, nil
	}
	s.updates[u.Round][u.PeerID] = u
	return true, nil
}

func (n *node) Updates(_ context.Context, _ domain.Tx, id uuid.UUID, round int) ([]federated.Update, error) {
	var out []federated.Update
	for _, u := range n.sessions[id].updates[round] {
		u.Node = n.peer(u.PeerID).NodeID
		out = append(out, u)
	}
	return out, nil
}

func (n *node) ClearUpdateBlobs(_ context.Context, _ domain.Tx, id uuid.UUID, round int) error {
	ups := n.sessions[id].updates[round]
	for k, u := range ups {
		u.Blob = nil
		ups[k] = u
	}
	return nil
}

func (n *node) InsertJob(_ context.Context, _ domain.Tx, j federated.JobRecord) error {
	n.jobs = append(n.jobs, j)
	return nil
}

func (n *node) FinishJob(_ context.Context, _ domain.Tx, j federated.JobRecord) error {
	for i := range n.jobs {
		if n.jobs[i].ID == j.ID {
			n.jobs[i] = j
		}
	}
	return nil
}

func (n *node) Jobs(context.Context, domain.Tx, uuid.UUID) ([]federated.JobRecord, error) {
	return n.jobs, nil
}

func (n *node) UpsertPrediction(_ context.Context, _ domain.Tx, p federated.Prediction) error {
	n.preds[p.PatientID] = p
	return nil
}

func (n *node) PatientPredictions(_ context.Context, _ domain.Tx, id uuid.UUID) ([]federated.Prediction, error) {
	if p, ok := n.preds[id]; ok {
		return []federated.Prediction{p}, nil
	}
	return nil, nil
}

func (n *node) InsertRunLog(_ context.Context, _ domain.Tx, e federated.LogEntry) error {
	n.log = append(n.log, e)
	return nil
}
