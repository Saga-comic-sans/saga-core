//go:build integration

package integration

import (
	"bytes"
	"context"
	stdjson "encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/internal/node/api"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
)

// doVersion is do with an If-Match header.
func (c *client) doVersion(method, path string, version int, body any) (int, map[string]any) {
	c.t.Helper()
	b, _ := stdjson.Marshal(body)
	req, _ := http.NewRequest(method, c.e.srv.URL+api.BasePath+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", strconv.Itoa(version))
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	_ = stdjson.Unmarshal(raw, &out)
	return res.StatusCode, out
}

// apply runs a domain apply function in its own transaction, as the NATS consumer does.
func (e *env) apply(t *testing.T, fn func(context.Context, any, string, []byte) error, origin string, data any) error {
	t.Helper()
	b, err := stdjson.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return pgx.BeginFunc(context.Background(), e.pool, func(tx pgx.Tx) error { return fn(context.Background(), tx, origin, b) })
}

func (e *env) workflow(t *testing.T, c *client, code, definedBy string) map[string]any {
	t.Helper()
	st, b := c.do("GET", "/workflows", nil)
	want(t, st, b, 200, "")
	for _, x := range b["list"].([]any) {
		w := x.(map[string]any)
		if w["code"] == code && w["definedBy"] == definedBy {
			return w
		}
	}
	t.Fatalf("no %s defined by %s in %v", code, definedBy, b["list"])
	return nil
}

func publishedData(code string, version int, title string) workflows.PublishedData {
	return workflows.PublishedData{
		Code: code, Title: title, Danger: "high", Resource: "Beds", ResourceType: "bed", Targets: []string{"node-a"},
		MaxResponders: 2, Roles: []string{"Intensivist"}, Fields: []workflows.Field{{ID: "mrn", Label: "MRN", Type: "text", Required: true}},
		ResponseMinutes: 60, Nodes: workflows.DefaultNodes(), PublishedVersion: version, DefinedBy: "Dr. Benali",
		PublishedAt: time.Now().UTC(),
	}
}

func TestWorkflowDefinitions(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, admin)
	self, oran := e.hospital(t, "node-a"), e.hospital(t, "node-b")

	t.Run("seeded starters belong to this node", func(t *testing.T) {
		st, b := c.do("GET", "/workflows", nil)
		want(t, st, b, 200, "")
		list := b["list"].([]any)
		if len(list) != 8 {
			t.Fatalf("%d workflows, want the 8 starters", len(list))
		}
		w := e.workflow(t, c, "WF-014", self)
		if w["status"] != "active" || w["danger"] != "critical" || len(w["fields"].([]any)) != 4 || len(w["targets"].([]any)) != 0 {
			t.Fatalf("WF-014 = %v", w)
		}
		st, b = c.do("GET", "/workflows/"+w["id"].(string), nil)
		want(t, st, b, 200, "")
		st, b = c.do("GET", "/workflows/00000000-0000-7000-8000-000000000000", nil)
		want(t, st, b, 404, "not_found")
		st, b = e.client(t).do("GET", "/workflows", nil)
		want(t, st, b, 401, "unauthenticated")
	})

	t.Run("draft, save, publish, archive, restore", func(t *testing.T) {
		var w map[string]any
		e.write(t, 0, func() {
			var st int
			st, w = c.do("POST", "/workflows", nil)
			want(t, st, w, 201, "")
		})
		if w["code"] != "WF-017" || w["status"] != "draft" || w["definedBy"] != self {
			t.Fatalf("draft = %v", w)
		}
		id := w["id"].(string)
		version := int(w["version"].(float64))

		w["title"], w["targets"] = "Neonatal transport", []string{oran}
		st, b := c.doVersion("PUT", "/workflows/"+id, version+5, w)
		want(t, st, b, 409, "conflict")
		bad := map[string]any{}
		for k, v := range w {
			bad[k] = v
		}
		bad["maxResponders"] = 4
		st, b = c.do("PUT", "/workflows/"+id, bad)
		want(t, st, b, 422, "validation")
		e.write(t, 0, func() {
			st, b = c.doVersion("PUT", "/workflows/"+id, version, w)
			want(t, st, b, 200, "")
		})
		if b["title"] != "Neonatal transport" || int(b["version"].(float64)) != version+1 {
			t.Fatalf("saved = %v", b)
		}

		st, b = c.do("PATCH", "/workflows/"+id+"/status", map[string]string{"status": "active"})
		want(t, st, b, 422, "validation")

		e.write(t, 1, func() {
			st, b = c.do("POST", "/workflows/"+id+"/publish", nil)
			want(t, st, b, 200, "")
		})
		if b["status"] != "active" {
			t.Fatalf("published = %v", b)
		}
		if n := e.count(t, `SELECT count(*) FROM outbox o JOIN peers p ON p.id = ANY(o.to_peer_ids)
			WHERE o.type = 'workflow.published' AND o.aggregate_id = $1 AND p.node_id = 'node-b'`, id); n != 1 {
			t.Fatalf("%d workflow.published rows to node-b", n)
		}
		if got := e.str(t, `SELECT data->>'published_version' FROM outbox WHERE aggregate_id = $1`, id); got != "1" {
			t.Fatalf("published_version = %s", got)
		}

		e.write(t, 1, func() {
			st, b = c.do("PATCH", "/workflows/"+id+"/status", map[string]string{"status": "archived"})
			want(t, st, b, 200, "")
		})
		e.write(t, 1, func() {
			st, b = c.do("PATCH", "/workflows/"+id+"/status", map[string]string{"status": "active"})
			want(t, st, b, 200, "")
		})
		if e.count(t, "SELECT count(*) FROM outbox WHERE aggregate_id = $1 AND type = 'workflow.archived'", id) != 1 {
			t.Fatal("no workflow.archived row")
		}
	})

	t.Run("definitions published by a peer", func(t *testing.T) {
		if err := e.apply(t, applyPublished(e), "node-b", publishedData("WF-014", 2, "ICU bed from Oran")); err != nil {
			t.Fatal(err)
		}
		w := e.workflow(t, c, "WF-014", oran)
		if w["title"] != "ICU bed from Oran" || w["status"] != "active" {
			t.Fatalf("copy = %v", w)
		}
		if ts := w["targets"].([]any); len(ts) != 1 || ts[0] != self {
			t.Fatalf("copy targets = %v, want this node", ts)
		}
		e.workflow(t, c, "WF-014", self)

		if err := e.apply(t, applyPublished(e), "node-b", publishedData("WF-014", 1, "Older")); err != nil {
			t.Fatal(err)
		}
		if w := e.workflow(t, c, "WF-014", oran); w["title"] != "ICU bed from Oran" {
			t.Fatalf("an older version replaced the copy: %v", w)
		}
		if err := e.apply(t, applyPublished(e), "node-b", publishedData("WF-014", 3, "Newer")); err != nil {
			t.Fatal(err)
		}
		if w := e.workflow(t, c, "WF-014", oran); w["title"] != "Newer" {
			t.Fatalf("a newer version did not replace the copy: %v", w)
		}
		if n := e.count(t, "SELECT count(*) FROM workflows WHERE origin_peer_id = $1", oran); n != 1 {
			t.Fatalf("%d copies, want 1", n)
		}

		id := e.workflow(t, c, "WF-014", oran)["id"].(string)
		st, b := c.do("POST", "/workflows/"+id+"/publish", nil)
		want(t, st, b, 403, "forbidden")
		st, b = c.do("PATCH", "/workflows/"+id+"/status", map[string]string{"status": "archived"})
		want(t, st, b, 403, "forbidden")

		if err := e.apply(t, applyArchived(e), "node-b", workflows.ArchivedData{Code: "WF-014", PublishedVersion: 3}); err != nil {
			t.Fatal(err)
		}
		if w := e.workflow(t, c, "WF-014", oran); w["status"] != "archived" {
			t.Fatalf("copy after archive = %v", w)
		}
	})
}

func applyPublished(e *env) func(context.Context, any, string, []byte) error {
	return func(ctx context.Context, tx any, origin string, b []byte) error { return e.wf.ApplyPublished(ctx, tx, origin, b) }
}

func applyArchived(e *env) func(context.Context, any, string, []byte) error {
	return func(ctx context.Context, tx any, origin string, b []byte) error { return e.wf.ApplyArchived(ctx, tx, origin, b) }
}
