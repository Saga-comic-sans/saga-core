package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCORSGuard(t *testing.T) {
	h := cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) }))
	cases := []struct {
		name, host, origin, ctype string
		want                      int
	}{
		{"local app", "localhost:7900", "http://localhost:3009", "application/json", 202},
		{"curl, no origin", "127.0.0.1:7900", "", "application/json", 202},
		{"other site", "localhost:7900", "https://evil.example", "application/json", 403},
		{"lookalike origin", "localhost:7900", "http://localhost.evil.example", "application/json", 403},
		{"dns rebinding", "evil.example:7900", "http://evil.example:7900", "application/json", 403},
		{"simple form post", "localhost:7900", "http://localhost:3009", "text/plain", 415},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/nodes", strings.NewReader("{}"))
			r.Host = c.host
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			r.Header.Set("Content-Type", c.ctype)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("status %d, want %d", w.Code, c.want)
			}
		})
	}
}

func TestStateSurvivesRestart(t *testing.T) {
	state := t.TempDir() + "/jobs.json"
	a := &provisioner{state: state, jobs: map[string]*job{}}
	ready, starting := &job{ID: "node-e", Status: "ready", Slot: 5}, &job{ID: "node-f", Status: "provisioning", Slot: 6}
	a.jobs["node-e"], a.jobs["node-f"] = ready, starting
	a.set(ready, func(*job) {})

	b := &provisioner{state: state, jobs: map[string]*job{}}
	if err := b.load(); err != nil {
		t.Fatal(err)
	}
	if j := b.jobs["node-e"]; j == nil || j.Status != "ready" || j.Slot != 5 {
		t.Fatalf("node-e = %+v", j)
	}
	if j := b.jobs["node-f"]; j == nil || j.Status != "failed" || j.Error == "" {
		t.Fatalf("node-f = %+v, want failed after a restart", j)
	}
}
