//go:build integration

package integration

import (
	"bytes"
	"context"
	stdjson "encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hikiuzrx/saga/internal/node/api"
	analyticsapi "github.com/hikiuzrx/saga/internal/node/api/analytics"
	eventsapi "github.com/hikiuzrx/saga/internal/node/api/events"
	identityapi "github.com/hikiuzrx/saga/internal/node/api/identity"
	notificationsapi "github.com/hikiuzrx/saga/internal/node/api/notifications"
	patientsapi "github.com/hikiuzrx/saga/internal/node/api/patients"
	platformapi "github.com/hikiuzrx/saga/internal/node/api/platform"
	recordsapi "github.com/hikiuzrx/saga/internal/node/api/records"
	resourcesapi "github.com/hikiuzrx/saga/internal/node/api/resources"
	searchapi "github.com/hikiuzrx/saga/internal/node/api/search"
	workflowsapi "github.com/hikiuzrx/saga/internal/node/api/workflows"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/analytics"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/internal/node/domain/notifications"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/internal/node/domain/search"
	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/internal/node/seed"
	"github.com/hikiuzrx/saga/internal/node/store"
	"github.com/hikiuzrx/saga/internal/node/workflow"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/ids"
)

var testPeers = []config.Peer{
	{NodeID: "node-b", GRPCAddr: "grpc.node-b.saga:9090", NATSURL: "nats://nats.node-b.saga:4222"},
	{NodeID: "node-c", GRPCAddr: "grpc.node-c.saga:9090", NATSURL: "nats://nats.node-c.saga:4222"},
}

const (
	admin    = "yacine.haddad@chu-alger.dz"
	nurse    = "rania.djebbar@chu-alger.dz"
	password = seed.DemoPassword
)

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	srv    *httptest.Server
	seed   func()
	db     *store.Store
	notify *notifications.Service
	flows  *workflow.Service
}

func setup(t *testing.T) *env {
	t.Helper()
	url := testDatabaseURL(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("database %s is not reachable (start it with make up): %v", url, err)
	}
	t.Cleanup(pool.Close)

	db := store.New(pool, ids.UUIDv7{})
	clock := domain.SystemClock{}
	if err := db.SyncPeers(ctx, "node-a", testPeers, clock.Now()); err != nil {
		t.Fatal(err)
	}
	senv := seed.Env{Demo: true, Clock: clock, IDs: ids.UUIDv7{}, Node: "node-a"}
	idSvc := identity.NewService(db, db, db, clock, ids.UUIDv7{}, identity.Config{SessionTTL: time.Hour, Demo: true})
	platSvc := platform.NewService(db, db, db, clock, platform.Config{
		Demo: true, Reseed: func(ctx context.Context) error { return seed.Run(ctx, db, senv) },
	})
	listenCtx, stopListening := context.WithCancel(ctx)
	listener := store.NewListener(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	go listener.Run(listenCtx)
	notifySvc := notifications.NewService(db, db, db, db, clock, ids.UUIDv7{})
	resSvc := resources.NewService(resources.Deps{
		Tx: db, Repo: db, Audit: db, Outbox: db, Publish: db, Notifier: notifySvc, Clock: clock, IDs: ids.UUIDv7{},
	})
	patSvc := patients.NewService(db, db, db, clock, ids.UUIDv7{}, store.Files{Dir: t.TempDir(), IDs: ids.UUIDv7{}}, notifySvc)
	hlcClock, err := outbox.SeedClock(ctx, pool, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	emitter := outbox.NewEmitter("node-a", hlcClock, ids.UUIDv7{}, time.Now, outbox.DefaultRegistry)
	wfSvc := workflow.NewService(workflow.Deps{
		Tx: db, Repo: db, Audit: db, Events: store.NewEvents(emitter), Publish: db, Notifier: notifySvc, Clock: clock,
		IDs:   ids.UUIDv7{},
		Steps: workflow.ServiceSteps{Resources: resSvc, Patients: patSvc, Lookup: db, Notifier: notifySvc, Clock: clock},
	})
	server := &api.Server{
		Workflows:     workflowsapi.New(wfSvc),
		Identity:      identityapi.New(idSvc, clock),
		Platform:      platformapi.New(platSvc, clock, func(ctx context.Context) error { return pool.Ping(ctx) }),
		Patients:      patientsapi.New(patSvc),
		Records:       recordsapi.New(patSvc),
		Resources:     resourcesapi.New(resSvc),
		Notifications: notificationsapi.New(notifySvc),
		Events:        eventsapi.New(listener, time.Second),
		Palette:       searchapi.New(search.NewService(db, db.SearchRepo(), db, clock, ids.UUIDv7{})),
		Analytics:     analyticsapi.New(analytics.NewService(db.AnalyticsRepo(), clock), platSvc),
	}
	srv := httptest.NewServer(api.Handler(server, idSvc, db, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	t.Cleanup(stopListening)

	e := &env{t: t, pool: pool, srv: srv, db: db, notify: notifySvc, flows: wfSvc}
	e.seed = func() {
		if err := seed.Run(ctx, db, senv); err != nil {
			t.Fatal(err)
		}
	}
	e.seed()
	return e
}

type client struct {
	t *testing.T
	e *env
	c *http.Client
}

func (e *env) client(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, e: e, c: &http.Client{Jar: jar}}
}

func (e *env) signedIn(t *testing.T, email string) *client {
	t.Helper()
	c := e.client(t)
	if st, body := c.do("POST", "/auth/sign-in", map[string]string{"email": email, "password": password}); st != 200 {
		t.Fatalf("sign in %s: %d %s", email, st, body)
	}
	return c
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var r io.Reader
	if s, ok := body.(string); ok {
		r = strings.NewReader(s)
	} else if body != nil {
		b, _ := stdjson.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+api.BasePath+path, r)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	if len(raw) > 0 && raw[0] == '{' {
		_ = stdjson.Unmarshal(raw, &out)
	} else if len(raw) > 0 {
		out["list"] = nil
		var list []any
		_ = stdjson.Unmarshal(raw, &list)
		out["list"] = list
	}
	return res.StatusCode, out
}

func (e *env) auditCount(t *testing.T) int {
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_events").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) staffID(t *testing.T, email string) string {
	var id string
	err := e.pool.QueryRow(context.Background(), "SELECT id::text FROM staff WHERE email = $1 AND removed_at IS NULL", email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func want(t *testing.T, got int, body map[string]any, status int, code string) {
	t.Helper()
	if got != status || (code != "" && body["error"] != code) {
		t.Fatalf("got %d %v, want %d %s", got, body, status, code)
	}
}

func TestIdentity(t *testing.T) {
	e := setup(t)

	t.Run("sign-in", func(t *testing.T) {
		c := e.client(t)
		st, me := c.do("POST", "/auth/sign-in", map[string]string{"email": admin, "password": password})
		want(t, st, me, 200, "")
		if me["name"] != "Dr. Yacine Haddad" || me["admin"] != true {
			t.Fatalf("me = %v", me)
		}
		st, wrong := c.do("POST", "/auth/sign-in", map[string]string{"email": admin, "password": "nope"})
		want(t, st, wrong, 401, "unauthenticated")
		st, unknown := c.do("POST", "/auth/sign-in", map[string]string{"email": "nobody@chu-alger.dz", "password": "nope"})
		want(t, st, unknown, 401, "unauthenticated")
		if wrong["message"] != unknown["message"] {
			t.Fatalf("messages differ: %v / %v", wrong, unknown)
		}
		st, b := c.do("POST", "/auth/sign-in", "{bad")
		want(t, st, b, 400, "invalid")
		st, b = c.do("POST", "/auth/sign-in", map[string]string{"email": "", "password": ""})
		want(t, st, b, 422, "validation")
		const locked = "karim.meziane@chu-alger.dz"
		for range 5 {
			c.do("POST", "/auth/sign-in", map[string]string{"email": locked, "password": "nope"})
		}
		st, b = c.do("POST", "/auth/sign-in", map[string]string{"email": locked, "password": password})
		want(t, st, b, 429, "too_many_requests")
	})

	t.Run("no session", func(t *testing.T) {
		c := e.client(t)
		for _, p := range []struct{ m, p string }{
			{"GET", "/me"}, {"POST", "/auth/sign-out"}, {"GET", "/staff"}, {"GET", "/hospitals"}, {"GET", "/settings"},
			{"GET", "/audit"}, {"GET", "/departments"}, {"GET", "/roles"}, {"GET", "/notifications"}, {"POST", "/dev/reset"},
		} {
			st, b := c.do(p.m, p.p, nil)
			want(t, st, b, 401, "unauthenticated")
		}
	})

	t.Run("me", func(t *testing.T) {
		c := e.signedIn(t, admin)
		st, b := c.do("PATCH", "/me", map[string]string{"title": "Head of Cardiology", "locale": "fr"})
		want(t, st, b, 200, "")
		if b["locale"] != "fr" || b["title"] != "Head of Cardiology" {
			t.Fatalf("me = %v", b)
		}
		st, b = c.do("PATCH", "/me", map[string]string{"locale": "de"})
		want(t, st, b, 422, "validation")
		st, b = c.do("PATCH", "/me", map[string]string{"email": nurse})
		want(t, st, b, 409, "conflict")
		st, b = c.do("PATCH", "/me", "[")
		want(t, st, b, 400, "invalid")
	})

	t.Run("password and sessions", func(t *testing.T) {
		e.seed()
		other := e.signedIn(t, nurse)
		c := e.signedIn(t, nurse)
		st, b := c.do("GET", "/me/sessions", nil)
		want(t, st, b, 200, "")
		if len(b["list"].([]any)) != 2 {
			t.Fatalf("sessions = %v", b)
		}
		st, b = c.do("PUT", "/me/password", map[string]string{"current": "wrong", "next": "a-long-new-password"})
		want(t, st, b, 403, "forbidden")
		st, b = c.do("PUT", "/me/password", map[string]string{"current": password, "next": "short"})
		want(t, st, b, 422, "validation")
		st, b = c.do("PUT", "/me/password", "{")
		want(t, st, b, 400, "invalid")
		st, b = c.do("PUT", "/me/password", map[string]string{"current": password, "next": "a-long-new-password"})
		want(t, st, b, 204, "")
		st, b = other.do("GET", "/me", nil)
		want(t, st, b, 401, "unauthenticated")
		st, b = c.do("DELETE", "/me/sessions/01a263f6-a229-7a35-89f2-462762179132", nil)
		want(t, st, b, 404, "not_found")
		_, list := c.do("GET", "/me/sessions", nil)
		id := list["list"].([]any)[0].(map[string]any)["id"].(string)
		st, b = c.do("DELETE", "/me/sessions/"+id, nil)
		want(t, st, b, 204, "")
		st, b = c.do("GET", "/me", nil)
		want(t, st, b, 401, "unauthenticated")
	})

	t.Run("second factor", func(t *testing.T) {
		e.seed()
		c := e.signedIn(t, admin)
		st, b := c.do("GET", "/dev/second-factor", nil)
		want(t, st, b, 200, "")
		code := b["code"].(string)
		st, b = c.do("POST", "/auth/second-factor", map[string]string{"code": code})
		want(t, st, b, 204, "")
		n := e.signedIn(t, nurse)
		if _, err := e.pool.Exec(context.Background(), "DELETE FROM second_factors WHERE staff_id = $1", e.staffID(t, nurse)); err != nil {
			t.Fatal(err)
		}
		st, b = n.do("GET", "/dev/second-factor", nil)
		want(t, st, b, 404, "not_found")
		st, b = n.do("POST", "/auth/second-factor", map[string]string{"code": "123456"})
		want(t, st, b, 403, "forbidden")
		st, b = c.do("POST", "/auth/second-factor", map[string]string{"code": "12"})
		want(t, st, b, 422, "validation")
		st, b = c.do("POST", "/auth/second-factor", "{")
		want(t, st, b, 400, "invalid")
	})

	t.Run("lists", func(t *testing.T) {
		e.seed()
		c := e.signedIn(t, nurse)
		for path, n := range map[string]int{"/departments": 7, "/roles": 8, "/hospitals": 3} {
			st, b := c.do("GET", path, nil)
			want(t, st, b, 200, "")
			if got := len(b["list"].([]any)); got != n {
				t.Fatalf("%s: %d rows, want %d", path, got, n)
			}
		}
		st, b := c.do("GET", "/staff", nil)
		want(t, st, b, 200, "")
		if got := len(b["list"].([]any)); got < 18 {
			t.Fatalf("staff: %d rows", got)
		}
		_, list := c.do("GET", "/hospitals", nil)
		h := list["list"].([]any)[0].(map[string]any)
		st, b = c.do("GET", "/hospitals/"+h["id"].(string), nil)
		want(t, st, b, 200, "")
		if b["status"] != "local" || b["name"] != "CHU Alger" {
			t.Fatalf("self = %v", b)
		}
		st, b = c.do("GET", "/hospitals/01a263f6-a229-7a35-89f2-462762179132", nil)
		want(t, st, b, 404, "not_found")
	})

	t.Run("invite and join", func(t *testing.T) {
		e.seed()
		a := e.signedIn(t, admin)
		inv := map[string]string{"name": "Nadia Ferhat", "email": "nadia.ferhat@chu-alger.dz", "role": "Nurse", "departmentId": "oncology"}
		before := e.auditCount(t)
		st, b := a.do("POST", "/staff/invites", inv)
		want(t, st, b, 201, "")
		if e.auditCount(t) != before+1 {
			t.Fatal("invite must write exactly one audit row")
		}
		code := b["code"].(string)
		st, b = a.do("POST", "/staff/invites", inv)
		want(t, st, b, 409, "conflict")
		st, b = a.do("POST", "/staff/invites", map[string]string{"name": "X", "email": "x@chu-alger.dz", "role": "Pilot", "departmentId": "oncology"})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/staff/invites", "{")
		want(t, st, b, 400, "invalid")
		st, b = e.signedIn(t, nurse).do("POST", "/staff/invites", inv)
		want(t, st, b, 403, "forbidden")

		j := e.client(t)
		join := map[string]string{"code": code, "name": "Nadia Ferhat", "departmentId": "oncology", "password": "12345678901"}
		st, b = j.do("POST", "/auth/join", join)
		want(t, st, b, 422, "validation")
		join["password"] = "123456789012"
		before = e.auditCount(t)
		st, b = j.do("POST", "/auth/join", join)
		want(t, st, b, 200, "")
		if e.auditCount(t) != before+1 {
			t.Fatal("join must write exactly one audit row")
		}
		st, b = j.do("GET", "/me", nil)
		want(t, st, b, 200, "")
		if b["email"] != "nadia.ferhat@chu-alger.dz" || b["role"] != "Nurse" {
			t.Fatalf("me = %v", b)
		}
		st, b = e.client(t).do("POST", "/auth/join", join)
		want(t, st, b, 404, "not_found")
		st, b = e.client(t).do("POST", "/auth/join", "{")
		want(t, st, b, 400, "invalid")
	})

	t.Run("staff admin rules", func(t *testing.T) {
		e.seed()
		a, n := e.signedIn(t, admin), e.signedIn(t, nurse)
		adminID, nurseID := e.staffID(t, admin), e.staffID(t, nurse)

		before := e.auditCount(t)
		st, b := n.do("PATCH", "/staff/"+nurseID, map[string]any{"admin": true})
		want(t, st, b, 403, "forbidden")
		var action string
		_ = e.pool.QueryRow(context.Background(), "SELECT action FROM audit_events ORDER BY id DESC LIMIT 1").Scan(&action)
		if e.auditCount(t) != before+1 || action != "deny" {
			t.Fatalf("want one deny row, got %d new, last %q", e.auditCount(t)-before, action)
		}
		st, b = a.do("PATCH", "/staff/"+adminID, map[string]any{"admin": false})
		want(t, st, b, 403, "forbidden")
		st, b = a.do("PATCH", "/staff/"+nurseID, map[string]any{"role": "Pilot"})
		want(t, st, b, 422, "validation")
		st, b = a.do("PATCH", "/staff/01a263f6-a229-7a35-89f2-462762179132", map[string]any{"role": "Nurse"})
		want(t, st, b, 404, "not_found")
		st, b = a.do("PATCH", "/staff/"+nurseID, "{")
		want(t, st, b, 400, "invalid")
		before = e.auditCount(t)
		st, b = a.do("PATCH", "/staff/"+nurseID, map[string]any{"role": "Head nurse", "departmentId": "icu"})
		want(t, st, b, 200, "")
		if b["role"] != "Head nurse" || b["departmentId"] != "icu" || e.auditCount(t) != before+1 {
			t.Fatalf("staff = %v", b)
		}

		st, b = n.do("DELETE", "/staff/"+adminID, nil)
		want(t, st, b, 403, "forbidden")
		st, b = a.do("DELETE", "/staff/"+adminID, nil)
		want(t, st, b, 403, "forbidden")
		st, b = a.do("DELETE", "/staff/01a263f6-a229-7a35-89f2-462762179132", nil)
		want(t, st, b, 404, "not_found")
		st, b = a.do("DELETE", "/staff/"+nurseID, nil)
		want(t, st, b, 204, "")
		st, b = n.do("GET", "/me", nil)
		want(t, st, b, 401, "unauthenticated")
	})

	t.Run("settings", func(t *testing.T) {
		e.seed()
		a, n := e.signedIn(t, admin), e.signedIn(t, nurse)
		st, b := n.do("GET", "/settings", nil)
		want(t, st, b, 200, "")
		st, b = n.do("PATCH", "/settings", map[string]any{"offlineMode": true})
		want(t, st, b, 403, "forbidden")
		st, b = n.do("PATCH", "/settings", map[string]any{"digest": "weekly"})
		want(t, st, b, 200, "")
		st, b = a.do("PATCH", "/settings", map[string]any{"digest": "hourly"})
		want(t, st, b, 422, "validation")
		st, b = a.do("PATCH", "/settings", "{")
		want(t, st, b, 400, "invalid")
		st, b = a.do("PATCH", "/settings", map[string]any{"offlineMode": true})
		want(t, st, b, 200, "")
		_, list := a.do("GET", "/hospitals", nil)
		for _, h := range list["list"].([]any) {
			h := h.(map[string]any)
			if h["status"] != "local" && h["status"] != "offline" {
				t.Fatalf("offline mode: %v is %v", h["name"], h["status"])
			}
		}
	})

	t.Run("audit", func(t *testing.T) {
		e.seed()
		a, n := e.signedIn(t, admin), e.signedIn(t, nurse)
		st, b := a.do("GET", "/audit?page=1&pageSize=5", nil)
		want(t, st, b, 200, "")
		if len(b["rows"].([]any)) != 5 || b["total"].(float64) < 11 {
			t.Fatalf("audit page = %v", b)
		}
		st, b = n.do("GET", "/audit", nil)
		want(t, st, b, 403, "forbidden")
		st, b = n.do("GET", "/audit/verify", nil)
		want(t, st, b, 403, "forbidden")
		st, b = a.do("GET", "/audit/verify", nil)
		want(t, st, b, 200, "")
		if b["valid"] != true {
			t.Fatalf("verify = %v", b)
		}

		var id string
		ctx := context.Background()
		_, err := e.pool.Exec(ctx, "ALTER TABLE audit_events DISABLE TRIGGER audit_events_no_change")
		if err == nil {
			err = e.pool.QueryRow(ctx, "UPDATE audit_events SET target = 'tampered' WHERE id = (SELECT id FROM audit_events ORDER BY id LIMIT 1 OFFSET 2) RETURNING id::text").Scan(&id)
		}
		_, err2 := e.pool.Exec(ctx, "ALTER TABLE audit_events ENABLE TRIGGER audit_events_no_change")
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		st, b = a.do("GET", "/audit/verify", nil)
		want(t, st, b, 200, "")
		if b["valid"] != false || b["brokenAt"] != id {
			t.Fatalf("verify after tampering = %v, want broken at %s", b, id)
		}
		e.seed()
	})

	t.Run("sign-out, reset and not implemented", func(t *testing.T) {
		e.seed()
		c := e.signedIn(t, admin)
		st, b := c.do("GET", "/assistant/threads", nil)
		want(t, st, b, 501, "not_implemented")
		st, b = c.do("POST", "/dev/reset", nil)
		want(t, st, b, 204, "")
		st, b = c.do("GET", "/me", nil)
		want(t, st, b, 401, "unauthenticated")
		c = e.signedIn(t, admin)
		st, b = c.do("POST", "/auth/sign-out", nil)
		want(t, st, b, 204, "")
		st, b = c.do("GET", "/me", nil)
		want(t, st, b, 401, "unauthenticated")
	})
}
