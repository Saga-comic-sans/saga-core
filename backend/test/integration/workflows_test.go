//go:build integration

package integration

import (
	"context"
	stdjson "encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

// receive applies an event as if node sent it, the way the NATS consumer does.
func (e *env) receive(t *testing.T, node, typ string, data any) {
	t.Helper()
	b, _ := stdjson.Marshal(data)
	ctx := context.Background()
	if err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error { return e.flows.Apply(ctx, tx, node, typ, b) }); err != nil {
		t.Fatalf("apply %s from %s: %v", typ, node, err)
	}
}

func (e *env) outboxTo(t *testing.T, typ string, id string) (count int, toAll bool) {
	t.Helper()
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*), coalesce(bool_and(to_peer_ids IS NULL), false) FROM outbox WHERE type = $1 AND aggregate_id = $2`, typ, id,
	).Scan(&count, &toAll); err != nil {
		t.Fatal(err)
	}
	return count, toAll
}

func find(list []any, id string) map[string]any {
	for _, x := range list {
		if m := x.(map[string]any); m["id"] == id {
			return m
		}
	}
	return nil
}

func TestWorkflowsOverTheNetwork(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, admin)

	st, body := c.do("GET", "/workflows", nil)
	if st != 200 || len(body["list"].([]any)) != 8 {
		t.Fatalf("starter workflows: %d %v", st, body)
	}

	st, w := c.do("POST", "/workflows", nil)
	if st != 201 || w["code"] != "WF-017" || w["status"] != "draft" || w["own"] != true {
		t.Fatalf("draft: %d %v", st, w)
	}
	id := w["id"].(string)
	w["title"], w["danger"], w["responseMinutes"] = "Blood transfer request (test)", "critical", 10
	w["fields"] = []map[string]any{
		{"id": "blood", "label": "Blood type", "type": "select", "required": true, "options": []string{"O−", "A+"}},
		{"id": "units", "label": "Units", "type": "number", "required": true},
	}
	if st, body = c.doIfMatch("PUT", "/workflows/"+id, num(w["version"])+3, w); st != 409 {
		t.Fatalf("stale If-Match: %d %v", st, body)
	}
	if st, w = c.doIfMatch("PUT", "/workflows/"+id, num(w["version"]), w); st != 200 || w["title"] != "Blood transfer request (test)" {
		t.Fatalf("save: %d %v", st, w)
	}
	if st, w = c.do("POST", "/workflows/"+id+"/publish", nil); st != 200 || w["status"] != "active" || num(w["publishedVersion"]) != 1 {
		t.Fatalf("publish: %d %v", st, w)
	}
	if n, all := e.outboxTo(t, "workflow.published", id); n != 1 || !all {
		t.Fatalf("workflow.published outbox rows: %d, to all %v", n, all)
	}

	if st, body = c.do("POST", "/workflows/"+id+"/runs", map[string]any{"values": map[string]string{"blood": "B+"}}); st != 422 {
		t.Fatalf("bad values: %d %v", st, body)
	}
	st, run := c.do("POST", "/workflows/"+id+"/runs", map[string]any{"values": map[string]string{"blood": "O−", "units": "4"}})
	if st != 201 || run["status"] != "pending" || run["direction"] != "outgoing" || len(run["toHospitalIds"].([]any)) != 2 {
		t.Fatalf("launch: %d %v", st, run)
	}
	runID := run["id"].(string)
	if n, all := e.outboxTo(t, "run.created", runID); n != 1 || all {
		t.Fatalf("run.created outbox rows: %d, to all %v", n, all)
	}

	e.receive(t, "node-b", "run.responded", map[string]any{
		"runId": runID, "decision": "accepted", "responder": "Dr. Benali", "answeredAt": time.Now().UTC(),
	})
	_, body = c.do("GET", "/requests", nil)
	if got := find(body["list"].([]any), runID); got == nil || got["status"] != "accepted" || got["responder"] != "Dr. Benali, node-b" {
		t.Fatalf("after node-b accepted: %v", got)
	}
	if st, body = c.do("POST", "/requests/"+runID+"/fulfil", nil); st != 200 || body["status"] != "fulfilled" {
		t.Fatalf("fulfil: %d %v", st, body)
	}
	if n, _ := e.outboxTo(t, "run.fulfilled", runID); n != 1 {
		t.Fatalf("run.fulfilled outbox rows: %d", n)
	}

	// node-b launches one of its workflows at this hospital.
	wfB, inID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	e.receive(t, "node-b", "run.created", map[string]any{
		"run": map[string]any{
			"id": inID, "workflowVersion": 2, "to": []string{"node-a"}, "title": "ICU patient transfer",
			"detail": "Support needed: Ventilation", "danger": "high", "values": map[string]string{"support": "Ventilation"},
			"dueAt": now.Add(time.Hour), "createdAt": now,
		},
		"workflow": map[string]any{
			"id": wfB, "node": "node-b", "code": "WF-011", "title": "ICU patient transfer", "danger": "high",
			"resource": "Beds", "resourceType": "bed", "targets": []string{}, "nearestFirst": true, "maxResponders": 3,
			"roles": []string{}, "fields": []map[string]any{{"id": "support", "label": "Support needed", "type": "text", "required": true}},
			"responseMinutes": 60, "escalateTo": "Network coordinator", "nodes": []any{}, "status": "active",
			"publishedVersion": 2, "definedBy": "Dr. Oran", "updatedAt": now,
		},
	})
	_, body = c.do("GET", "/requests", nil)
	if got := find(body["list"].([]any), inID.String()); got == nil || got["direction"] != "incoming" || got["status"] != "pending" {
		t.Fatalf("incoming run: %v", got)
	}
	if st, body = c.do("GET", "/workflows/"+wfB.String(), nil); st != 200 || body["own"] != false {
		t.Fatalf("node-b workflow stored here: %d %v", st, body)
	}
	if st, body = c.do("POST", "/workflows/"+wfB.String()+"/publish", nil); st != 403 {
		t.Fatalf("publishing node-b's workflow: %d %v", st, body)
	}
	if st, body = c.do("POST", "/requests/"+inID.String()+"/respond", map[string]string{"status": "declined"}); st != 422 {
		t.Fatalf("decline without note: %d %v", st, body)
	}
	st, body = c.do("POST", "/requests/"+inID.String()+"/respond", map[string]string{"status": "declined", "note": "ICU full"})
	if st != 200 || body["status"] != "declined" || body["note"] != "ICU full" {
		t.Fatalf("decline: %d %v", st, body)
	}
	if n, _ := e.outboxTo(t, "run.responded", inID.String()); n != 1 {
		t.Fatalf("run.responded outbox rows: %d", n)
	}

	// A run past its deadline expires.
	late := uuid.New()
	e.receive(t, "node-b", "run.created", map[string]any{
		"run": map[string]any{
			"id": late, "workflowVersion": 2, "to": []string{"node-a"}, "title": "ICU patient transfer", "danger": "high",
			"values": map[string]string{}, "dueAt": now.Add(-time.Minute), "createdAt": now.Add(-time.Hour),
		},
		"workflow": map[string]any{"id": wfB, "node": "node-b", "code": "WF-011", "title": "ICU patient transfer",
			"danger": "high", "resourceType": "bed", "maxResponders": 3, "responseMinutes": 60, "status": "active",
			"publishedVersion": 2, "updatedAt": now},
	})
	if n, err := e.flows.CloseOverdue(context.Background()); err != nil || n != 1 {
		t.Fatalf("close overdue: %d %v", n, err)
	}
	_, body = c.do("GET", "/requests", nil)
	if got := find(body["list"].([]any), late.String()); got["status"] != "expired" {
		t.Fatalf("late run: %v", got)
	}
}

func TestInternalWorkflowSteps(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, admin)
	resID := e.text(t, "SELECT id::text FROM resources WHERE type = 'blood' AND origin_peer_id IS NULL ORDER BY code LIMIT 1")
	code := e.text(t, "SELECT code FROM resources WHERE id = $1", resID)
	qty := func() string { return e.text(t, "SELECT quantity::text FROM resources WHERE id = $1", resID) }
	before := qty()
	mrn := e.text(t, "SELECT mrn FROM patients WHERE origin_peer_id IS NULL ORDER BY mrn LIMIT 1")

	_, w := c.do("POST", "/workflows", nil)
	id := w["id"].(string)
	w["title"], w["scope"] = "Internal ICU admission (test)", "internal"
	w["fields"] = []map[string]any{
		{"id": "mrn", "label": "MRN", "type": "text", "required": true},
		{"id": "units", "label": "Units", "type": "number", "required": true},
	}
	w["actions"] = []map[string]any{
		{"id": "take", "on": "launch", "kind": "resource", "op": "decrease", "resource": code, "value": "{{units}}"},
		{"id": "ward", "on": "accept", "kind": "patient", "op": "ward", "value": "ICU"},
		{"id": "tell", "on": "accept", "kind": "notify", "role": "Head nurse", "message": "{{mrn}} moves to ICU"},
		{"id": "loc", "on": "fulfil", "kind": "row", "table": "resources", "field": "location", "row": resID, "value": "ICU fridge"},
	}
	st, w := c.doIfMatch("PUT", "/workflows/"+id, num(w["version"]), w)
	if st != 200 || w["scope"] != "internal" || len(w["actions"].([]any)) != 4 {
		t.Fatalf("save: %d %v", st, w)
	}
	if st, w = c.do("POST", "/workflows/"+id+"/publish", nil); st != 200 {
		t.Fatalf("publish: %d %v", st, w)
	}
	if n, _ := e.outboxTo(t, "workflow.published", id); n != 0 {
		t.Fatalf("an internal workflow is not announced to peers: %d rows", n)
	}
	st, run := c.do("POST", "/workflows/"+id+"/runs", map[string]any{"values": map[string]string{"mrn": mrn, "units": "2"}})
	if st != 201 || run["internal"] != true || len(run["toHospitalIds"].([]any)) != 0 {
		t.Fatalf("launch: %d %v", st, run)
	}
	runID := run["id"].(string)
	if got := qty(); num2(got) != num2(before)-2 {
		t.Fatalf("launch step: stock %s → %s, want minus 2", before, got)
	}
	if st, body := c.do("POST", "/requests/"+runID+"/respond", map[string]string{"status": "accepted", "note": "bed ready"}); st != 200 || body["status"] != "accepted" {
		t.Fatalf("internal accept: %d %v", st, body)
	}
	if ward := e.text(t, "SELECT ward FROM patients WHERE mrn = $1 AND origin_peer_id IS NULL", mrn); ward != "ICU" {
		t.Fatalf("accept step: ward %q", ward)
	}
	if st, body := c.do("POST", "/requests/"+runID+"/fulfil", nil); st != 200 {
		t.Fatalf("fulfil: %d %v", st, body)
	}
	if loc := e.text(t, "SELECT location FROM resources WHERE id = $1", resID); loc != "ICU fridge" {
		t.Fatalf("row step: location %q", loc)
	}
	_, body := c.do("GET", "/requests/"+runID+"/log", nil)
	var kinds []string
	for _, x := range body["list"].([]any) {
		kinds = append(kinds, x.(map[string]any)["kind"].(string))
	}
	want := []string{"launched", "sent", "action", "accepted", "action", "action", "fulfilled", "action"}
	if len(kinds) != len(want) {
		t.Fatalf("log %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("log %v, want %v", kinds, want)
		}
	}

	// A step on a closed table fails the launch and changes nothing.
	_, w2 := c.do("POST", "/workflows", nil)
	id2 := w2["id"].(string)
	w2["scope"], w2["fields"] = "internal", []map[string]any{}
	w2["actions"] = []map[string]any{
		{"id": "take", "on": "launch", "kind": "resource", "op": "decrease", "resource": code, "value": "1"},
		{"id": "evil", "on": "launch", "kind": "row", "table": "staff", "field": "network_admin", "row": resID, "value": "true"},
	}
	c.doIfMatch("PUT", "/workflows/"+id2, num(w2["version"]), w2)
	c.do("POST", "/workflows/"+id2+"/publish", nil)
	stock := qty()
	if st, body := c.do("POST", "/workflows/"+id2+"/runs", map[string]any{"values": map[string]string{}}); st != 422 {
		t.Fatalf("row step on staff: %d %v", st, body)
	}
	if qty() != stock {
		t.Fatal("the failed launch must roll back the earlier step")
	}
}

func num2(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}
