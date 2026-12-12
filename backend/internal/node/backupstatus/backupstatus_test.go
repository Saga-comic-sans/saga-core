package backupstatus_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hikiuzrx/saga/internal/node/backupstatus"
)

func TestReadsPDAndAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/backups":
			_, _ = w.Write([]byte(`{"backups":{"node-a":{"owner":"node-a","replicas":["node-c","node-b"],"latest_base":"base-1","latest_base_unix_ms":1797045485672,"safe_wal":{"node-b":"0000000100000000000000AA"}}}}`))
		case "/healthz":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"backup":{"queue_size":3,"oldest_unsafe_age_seconds":12.5,"replicas":{"node-c":{"lag":3},"node-b":{"lag":0}},"under_replicated":true}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := backupstatus.New("node-a")
	c.PDURL, c.AgentURL = srv.URL, srv.URL

	mesh, err := c.Backups(context.Background())
	if err != nil || len(mesh) != 1 {
		t.Fatalf("Backups: %v %+v", err, mesh)
	}
	e := mesh[0]
	if e.Node != "node-a" || e.LatestBaseAt == nil || len(e.Replicas) != 2 || e.Replicas[1].SafeWAL != "0000000100000000000000AA" {
		t.Fatalf("mesh entry: %+v", e)
	}

	a, err := c.Status(context.Background())
	if err != nil {
		t.Fatalf("Status (503 body is still a report): %v", err)
	}
	if a.QueueSize != 3 || !a.UnderReplicated || len(a.Replicas) != 2 || a.Replicas[0].Node != "node-b" || a.Replicas[1].Lag != 3 {
		t.Fatalf("agent: %+v", a)
	}
}

func TestUnreachableIsAnError(t *testing.T) {
	c := backupstatus.New("node-a")
	c.PDURL, c.AgentURL = "http://127.0.0.1:1", "http://127.0.0.1:1"
	if _, err := c.Backups(context.Background()); err == nil {
		t.Fatal("want an error when PD is unreachable")
	}
	if _, err := c.Status(context.Background()); err == nil {
		t.Fatal("want an error when the agent is unreachable")
	}
}
