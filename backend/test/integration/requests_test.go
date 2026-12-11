//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// request returns the request id from GET /requests.
func (e *env) request(t *testing.T, c *client, id string) map[string]any {
	t.Helper()
	st, b := c.do("GET", "/requests", nil)
	want(t, st, b, 200, "")
	for _, x := range b["list"].([]any) {
		if r := x.(map[string]any); r["id"] == id {
			return r
		}
	}
	t.Fatalf("no request %s in %v", id, b["list"])
	return nil
}

func TestNetworkRequests(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, admin)
	self, oran, consta := e.hospital(t, "node-a"), e.hospital(t, "node-b"), e.hospital(t, "node-c")
	wf := e.workflow(t, c, "WF-014", self)
	values := map[string]string{"mrn": "MRN-TEST-1", "blood": "O+", "units": "4"}

	t.Run("launch, answers from peers, fulfil", func(t *testing.T) {
		st, b := c.do("POST", "/workflows/"+wf["id"].(string)+"/runs", map[string]any{"values": map[string]string{"units": "x"}})
		want(t, st, b, 422, "validation")

		var r map[string]any
		e.write(t, 1, func() {
			st, r = c.do("POST", "/workflows/"+wf["id"].(string)+"/runs", map[string]any{"values": values, "targets": []string{oran, consta}})
			want(t, st, r, 201, "")
		})
		if r["direction"] != "outgoing" || r["status"] != "pending" || r["fromHospitalId"] != self || len(r["toHospitalIds"].([]any)) != 2 {
			t.Fatalf("launched = %v", r)
		}
		id := r["id"].(string)
		if got := e.str(t, `SELECT data->'workflow'->>'code' FROM outbox WHERE type = 'run.created' AND aggregate_id = $1`, id); got != "WF-014" {
			t.Fatalf("run.created carries workflow %q", got)
		}

		runID, _ := uuid.Parse(id)
		answer := func(origin, decision, reason string) error {
			return e.apply(t, applyAnswered(e), origin, workflows.RunAnsweredData{
				RunID: runID, Decision: decision, Reason: reason, Responder: "Dr. Benali", AnsweredAt: time.Now().UTC(),
			})
		}
		if err := answer("node-c", "declined", "No O+ left"); err != nil {
			t.Fatal(err)
		}
		if got := e.request(t, c, id); got["status"] != "pending" {
			t.Fatalf("after one decline = %v", got)
		}
		st, b = c.do("POST", "/requests/"+id+"/fulfil", nil)
		want(t, st, b, 409, "conflict")
		if err := answer("node-b", "accepted", ""); err != nil {
			t.Fatal(err)
		}
		if got := e.request(t, c, id); got["status"] != "accepted" || got["responder"] != "Dr. Benali" {
			t.Fatalf("after an accept = %v", got)
		}
		if n := e.count(t, "SELECT count(*) FROM notifications WHERE run_id = $1 AND staff_id IS NOT NULL", id); n != 2 {
			t.Fatalf("%d notifications to the launcher, want 2", n)
		}

		st, b = c.do("POST", "/requests/"+id+"/respond", map[string]string{"status": "accepted"})
		want(t, st, b, 403, "forbidden")

		e.write(t, 1, func() {
			st, b = c.do("POST", "/requests/"+id+"/fulfil", nil)
			want(t, st, b, 200, "")
		})
		if b["status"] != "fulfilled" {
			t.Fatalf("fulfilled = %v", b)
		}
		if n := e.count(t, `SELECT count(*) FROM outbox o JOIN peers p ON p.id = ANY(o.to_peer_ids)
			WHERE o.type = 'run.fulfilled' AND o.aggregate_id = $1 AND p.node_id = 'node-b'`, id); n != 1 {
			t.Fatalf("%d run.fulfilled rows to node-b", n)
		}
	})

	t.Run("an incoming request answered here", func(t *testing.T) {
		data := workflows.RunCreatedData{
			RunID: uuid.New(), Title: "ICU bed from Oran", Detail: "WF-011 · sent to 2 hospitals", Danger: "high",
			Values: map[string]string{"mrn": "MRN-TEST-2"}, Targets: []string{"node-a", "node-c"}, MaxResponders: 2,
			DueAt: time.Now().Add(time.Hour).UTC(), CreatedAt: time.Now().UTC(), LaunchedBy: "Dr. Benali",
			Workflow: publishedData("WF-011", 1, "ICU bed from Oran"),
		}
		for range 2 {
			if err := e.apply(t, applyCreated(e), "node-b", data); err != nil {
				t.Fatal(err)
			}
		}
		id := data.RunID.String()
		r := e.request(t, c, id)
		if r["direction"] != "incoming" || r["status"] != "pending" || r["fromHospitalId"] != oran ||
			r["workflowId"] != e.workflow(t, c, "WF-011", oran)["id"] {
			t.Fatalf("incoming = %v", r)
		}
		if n := e.count(t, "SELECT count(*) FROM notifications WHERE run_id = $1 AND staff_id IS NULL", id); n != 1 {
			t.Fatalf("%d node-wide notifications, want 1", n)
		}

		st, b := c.do("POST", "/requests/"+id+"/respond", map[string]string{"status": "declined"})
		want(t, st, b, 422, "validation")
		st, b = c.do("POST", "/requests/"+id+"/fulfil", nil)
		want(t, st, b, 403, "forbidden")
		e.write(t, 1, func() {
			st, b = c.do("POST", "/requests/"+id+"/respond", map[string]string{"status": "declined", "note": "No ICU bed free"})
			want(t, st, b, 200, "")
		})
		vals, _ := b["values"].(map[string]any)
		if b["status"] != "declined" || vals["response"] != "No ICU bed free" {
			t.Fatalf("answered = %v", b)
		}
		if got := e.str(t, `SELECT data->>'decision' FROM outbox WHERE type = 'run.answered' AND aggregate_id = $1`, id); got != "declined" {
			t.Fatalf("run.answered decision %q", got)
		}
		st, b = c.do("POST", "/requests/"+id+"/respond", map[string]string{"status": "accepted"})
		want(t, st, b, 409, "conflict")
	})
}

func applyAnswered(e *env) func(context.Context, any, string, []byte) error {
	return func(ctx context.Context, tx any, origin string, b []byte) error {
		return e.wf.ApplyAnswered(ctx, tx, origin, b)
	}
}

func applyCreated(e *env) func(context.Context, any, string, []byte) error {
	return func(ctx context.Context, tx any, origin string, b []byte) error {
		return e.wf.ApplyCreated(ctx, tx, origin, b)
	}
}
