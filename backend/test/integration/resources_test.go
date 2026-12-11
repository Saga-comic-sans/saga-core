//go:build integration

// Integration tests of the resources, notifications and events endpoints.
package integration

import (
	"bufio"
	"bytes"
	"context"
	stdjson "encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/api"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// doIfMatch is do with an If-Match header.
func (c *client) doIfMatch(method, path string, version int, body any) (int, map[string]any) {
	c.t.Helper()
	b, _ := stdjson.Marshal(body)
	req, _ := http.NewRequest(method, c.e.srv.URL+api.BasePath+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", fmt.Sprint(version))
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = stdjson.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *env) text(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func num(v any) int { f, _ := v.(float64); return int(f) }

// sse is an open event stream.
type sse struct {
	events chan string // event names
	close  func()
}

func (c *client) stream(t *testing.T) *sse {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", c.e.srv.URL+api.BasePath+"/events", nil)
	res, err := c.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	s := &sse{events: make(chan string, 64), close: func() { cancel(); res.Body.Close() }}
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				s.events <- strings.TrimPrefix(line, "event: ")
			case line == ": heartbeat":
				s.events <- "heartbeat"
			}
		}
		close(s.events)
	}()
	t.Cleanup(s.close)
	return s
}

// await waits up to d for an event named name.
func (s *sse) await(t *testing.T, name string, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case e, ok := <-s.events:
			if !ok {
				t.Fatalf("stream closed before %s", name)
			}
			if e == name {
				return
			}
		case <-deadline:
			t.Fatalf("no %s event within %s", name, d)
		}
	}
}

// none checks that no event named name arrives within d.
func (s *sse) none(t *testing.T, name string, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case e := <-s.events:
			if e == name {
				t.Fatalf("unexpected %s event", name)
			}
		case <-deadline:
			return
		}
	}
}

func (e *env) resourceID(t *testing.T, code string) string {
	return e.text(t, "SELECT id::text FROM resources WHERE code = $1", code)
}

func TestResourcesList(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)

	st, body := c.do("GET", "/departments/cardiology/resources", nil)
	want(t, st, body, 200, "")
	items, _ := body["items"].([]any)
	if n := e.count(t, "SELECT count(*) FROM resources WHERE department_id = 'cardiology'"); len(items) != n || n != 33 {
		t.Errorf("items %d, SQL %d, want 33 (18 beds, 5 devices, 5 blood, 5 pharmacy)", len(items), n)
	}
	k, _ := body["kpis"].(map[string]any)
	sqlK := map[string]int{
		"bedsFree":         e.count(t, "SELECT count(*) FROM resources WHERE department_id='cardiology' AND type='bed' AND status='available'"),
		"bedsTotal":        e.count(t, "SELECT count(*) FROM resources WHERE department_id='cardiology' AND type='bed'"),
		"ventilatorsFree":  e.count(t, "SELECT count(*) FROM resources WHERE name LIKE 'Ventilator%' AND status='available'"),
		"ventilatorsTotal": e.count(t, "SELECT count(*) FROM resources WHERE name LIKE 'Ventilator%'"),
		"shared":           e.count(t, "SELECT count(*) FROM resources WHERE department_id='cardiology' AND shared"),
		"onLoan":           0,
		"oNeg":             8,
		"oNegThreshold":    10,
	}
	for name, n := range sqlK {
		if num(k[name]) != n {
			t.Errorf("kpi %s = %v, want %d", name, k[name], n)
		}
	}
	// Levels are computed: O− 8/(10×2.5) = 32 %, "8 units".
	for _, it := range items {
		r := it.(map[string]any)
		if r["code"] == "BB-ONEG-CAR" && (num(r["level"]) != 32 || r["levelLabel"] != "8 units" || r["status"] != "low") {
			t.Errorf("O− = %v", r)
		}
	}

	st, body = c.do("GET", "/departments/mars/resources", nil)
	want(t, st, body, 404, "not_found")
	st, body = e.client(t).do("GET", "/departments/cardiology/resources", nil)
	want(t, st, body, 401, "unauthenticated")

	// Seeding twice gives the same counts as the mocks.
	e.seed()
	if n := e.count(t, "SELECT count(*) FROM resources"); n != 173 {
		t.Errorf("resources after reseed = %d, want 173", n)
	}
	if n := e.count(t, "SELECT count(*) FROM notifications"); n != 6 {
		t.Errorf("notifications after reseed = %d, want 6", n)
	}
}

func TestResourceLowStockAlertOverSSE(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)
	tab1, tab2 := e.signedIn(t, admin).stream(t), c.stream(t)
	id := e.resourceID(t, "BB-ONEG-CAR")

	st, body := c.do("PATCH", "/resources/"+id, map[string]any{"quantity": 12})
	want(t, st, body, 200, "")
	if body["status"] != "available" {
		t.Fatalf("at 12: %v", body)
	}
	tab1.await(t, "resource", 2*time.Second)
	version := num(body["version"])
	alerts := func() int {
		return e.count(t, "SELECT count(*) FROM notifications WHERE kind='alert' AND title='O− packed red cells below safety stock'")
	}
	before := alerts()

	st, body = c.doIfMatch("PATCH", "/resources/"+id, version, map[string]any{"quantity": 8})
	want(t, st, body, 200, "")
	if body["status"] != "low" || num(body["level"]) != 32 || body["levelLabel"] != "8 units" || num(body["version"]) != version+1 {
		t.Errorf("at 8: %v", body)
	}
	if alerts() != before+1 {
		t.Errorf("alerts %d, want %d", alerts(), before+1)
	}
	tab1.await(t, "notification", 2*time.Second)
	tab2.await(t, "notification", 2*time.Second)

	st, body = c.do("PATCH", "/resources/"+id, map[string]any{"quantity": 7})
	want(t, st, body, 200, "")
	if alerts() != before+1 {
		t.Errorf("a second alert at 7: %d", alerts())
	}
	tab2.none(t, "notification", 500*time.Millisecond)

	// Errors.
	st, body = c.doIfMatch("PATCH", "/resources/"+id, version, map[string]any{"quantity": 6})
	want(t, st, body, 409, "conflict")
	st, body = c.do("PATCH", "/resources/"+uuid.New().String(), map[string]any{"sub": "x"})
	want(t, st, body, 404, "not_found")
	st, body = c.do("PATCH", "/resources/"+id, map[string]any{"quantity": -2})
	want(t, st, body, 422, "validation")
	st, body = c.do("PATCH", "/resources/"+id, "{not json")
	want(t, st, body, 400, "invalid")
	st, body = e.client(t).do("PATCH", "/resources/"+id, map[string]any{"sub": "x"})
	want(t, st, body, 401, "unauthenticated")
}

func TestResourceShared(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)
	bed := e.text(t, "SELECT id::text FROM resources WHERE type='bed' AND NOT shared AND department_id='cardiology' ORDER BY code LIMIT 1")
	peer := func() int { return e.count(t, "SELECT shared_resources FROM peers WHERE is_self") }
	sharedBefore := e.count(t, "SELECT count(*) FROM resources WHERE shared")
	peerBefore, audits := peer(), e.auditCount(t)

	st, body := c.do("PUT", "/resources/"+bed+"/shared", map[string]any{"shared": true})
	want(t, st, body, 200, "")
	if body["shared"] != true {
		t.Fatalf("%v", body)
	}
	if n := e.count(t, "SELECT count(*) FROM outbox WHERE type='resource.shared_changed' AND aggregate_id=$1", bed); n != 1 {
		t.Errorf("outbox rows %d, want 1", n)
	}
	if n := e.count(t, "SELECT count(*) FROM audit_events WHERE object_id=$1 AND action='offered to the network'", bed); n != 1 || e.auditCount(t) != audits+1 {
		t.Errorf("audit rows %d (total %d, was %d)", n, e.auditCount(t), audits)
	}
	if peer() == peerBefore || peer() != sharedBefore+1 {
		t.Errorf("peers.shared_resources %d, was %d; want %d", peer(), peerBefore, sharedBefore+1)
	}

	st, body = c.do("PUT", "/resources/"+uuid.New().String()+"/shared", map[string]any{"shared": true})
	want(t, st, body, 404, "not_found")
	st, body = c.do("PUT", "/resources/"+bed+"/shared", "{")
	want(t, st, body, 400, "invalid")
	st, body = e.client(t).do("PUT", "/resources/"+bed+"/shared", map[string]any{"shared": false})
	want(t, st, body, 401, "unauthenticated")
}

func TestResourceLoan(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)
	vent := e.text(t, "SELECT id::text FROM resources WHERE name LIKE 'Ventilator%' AND department_id='cardiology'")
	if _, err := e.pool.Exec(context.Background(), "UPDATE resources SET status='available' WHERE id=$1", vent); err != nil {
		t.Fatal(err)
	}
	oran := e.text(t, "SELECT id::text FROM peers WHERE name='CHU Oran'")
	onLoan := func() int {
		_, body := c.do("GET", "/departments/cardiology/resources", nil)
		return num(body["kpis"].(map[string]any)["onLoan"])
	}
	before := onLoan()
	due := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)

	st, loan := c.do("POST", "/resources/"+vent+"/loans", map[string]any{"hospitalId": oran, "quantity": 1, "dueAt": due})
	want(t, st, loan, 201, "")
	if e.text(t, "SELECT status FROM resources WHERE id=$1", vent) != "on-loan" || onLoan() != before+1 {
		t.Errorf("after loan: status %s, on-loan %d (was %d)", e.text(t, "SELECT status FROM resources WHERE id=$1", vent), onLoan(), before)
	}
	_, list := c.do("GET", "/departments/cardiology/resources", nil)
	for _, it := range list["items"].([]any) {
		if r := it.(map[string]any); r["id"] == vent && (r["loanedTo"] != oran || r["levelLabel"] != "On loan") {
			t.Errorf("listed ventilator %v", r)
		}
	}
	st, body := c.do("POST", "/resources/"+vent+"/loans", map[string]any{"hospitalId": oran, "quantity": 1, "dueAt": due})
	want(t, st, body, 409, "conflict")

	lid, _ := loan["id"].(string)
	st, body = c.do("POST", "/loans/"+lid+"/return", nil)
	want(t, st, body, 200, "")
	if body["returnedAt"] == nil || e.text(t, "SELECT status FROM resources WHERE id=$1", vent) != "available" || onLoan() != before {
		t.Errorf("after return: %v", body)
	}
	st, body = c.do("POST", "/loans/"+lid+"/return", nil)
	want(t, st, body, 409, "conflict")
	st, body = c.do("POST", "/loans/"+uuid.New().String()+"/return", nil)
	want(t, st, body, 404, "not_found")
	st, body = e.client(t).do("POST", "/loans/"+lid+"/return", nil)
	want(t, st, body, 401, "unauthenticated")

	st, body = c.do("POST", "/resources/"+uuid.New().String()+"/loans", map[string]any{"hospitalId": oran, "quantity": 1, "dueAt": due})
	want(t, st, body, 404, "not_found")
	st, body = c.do("POST", "/resources/"+vent+"/loans", map[string]any{"hospitalId": oran, "quantity": 1, "dueAt": "2020-01-01T00:00:00Z"})
	want(t, st, body, 422, "validation")
	st, body = c.do("POST", "/resources/"+vent+"/loans", "{")
	want(t, st, body, 400, "invalid")
	st, body = e.client(t).do("POST", "/resources/"+vent+"/loans", map[string]any{"hospitalId": oran, "quantity": 1, "dueAt": due})
	want(t, st, body, 401, "unauthenticated")
}

func TestResourceCreate(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)
	if _, err := e.pool.Exec(context.Background(), "UPDATE node_settings SET share_by_default = true"); err != nil {
		t.Fatal(err)
	}
	st, body := c.do("POST", "/resources", map[string]any{"name": "Bed 40", "type": "bed", "location": "Cardio B · floor 2", "departmentId": "cardiology"})
	want(t, st, body, 201, "")
	code, _ := body["code"].(string)
	if len(code) != 8 || !strings.HasPrefix(code, "BED-") || body["shared"] != true || body["status"] != "available" {
		t.Errorf("created %v", body)
	}
	st, body = c.do("POST", "/resources", map[string]any{"name": "B− packed red cells", "type": "blood", "location": "Blood bank", "departmentId": "cardiology", "quantity": 3})
	want(t, st, body, 201, "")
	if body["shared"] != false || body["levelLabel"] != "3 units" {
		t.Errorf("created %v", body)
	}

	st, body = c.do("POST", "/resources", map[string]any{"name": "x", "type": "bed", "location": "x", "departmentId": "mars"})
	want(t, st, body, 404, "not_found")
	st, body = c.do("POST", "/resources", map[string]any{"name": "", "type": "bed", "location": "x", "departmentId": "cardiology"})
	want(t, st, body, 422, "validation")
	st, body = c.do("POST", "/resources", "{")
	want(t, st, body, 400, "invalid")
	st, body = e.client(t).do("POST", "/resources", map[string]any{"name": "x", "type": "bed", "location": "x", "departmentId": "cardiology"})
	want(t, st, body, 401, "unauthenticated")
}

func TestNotifications(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)

	st, body := c.do("GET", "/notifications", nil)
	want(t, st, body, 200, "")
	list := body["list"].([]any)
	if len(list) != 6 {
		t.Fatalf("notifications %d, want the 6 seeded", len(list))
	}
	first := list[0].(map[string]any)
	unread := 0
	for _, n := range list {
		if n.(map[string]any)["read"] == false {
			unread++
		}
	}
	if first["title"] != "CHU Oran needs 4 units of O−" || unread != 3 {
		t.Errorf("first %v, unread %d (want newest first, 3 unread)", first["title"], unread)
	}

	st, body = c.do("POST", "/notifications/read", map[string]any{"ids": []string{first["id"].(string)}})
	want(t, st, body, 204, "")
	if n := e.count(t, "SELECT count(*) FROM notifications WHERE read_at IS NULL"); n != 2 {
		t.Errorf("unread after one %d, want 2", n)
	}
	st, body = c.do("POST", "/notifications/read", map[string]any{})
	want(t, st, body, 204, "")
	if n := e.count(t, "SELECT count(*) FROM notifications WHERE read_at IS NULL"); n != 0 {
		t.Errorf("unread after all %d, want 0", n)
	}

	st, body = c.do("POST", "/notifications/read", map[string]any{"ids": []string{"nope"}})
	want(t, st, body, 422, "validation")
	st, body = c.do("POST", "/notifications/read", "{")
	want(t, st, body, 400, "invalid")
	st, body = e.client(t).do("GET", "/notifications", nil)
	want(t, st, body, 401, "unauthenticated")
	st, body = e.client(t).do("POST", "/notifications/read", map[string]any{})
	want(t, st, body, 401, "unauthenticated")
}

// A member with comment notifications off gets no record notification; alerts
// still arrive. Mentions come with the records module; this drives the
// Notifier they will call, against the database.
func TestNotificationPreferences(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)
	st, body := c.do("PATCH", "/settings", map[string]any{"notifyRecords": false})
	want(t, st, body, 200, "")
	staff, err := uuid.Parse(e.staffID(t, nurse))
	if err != nil {
		t.Fatal(err)
	}
	notify := func(kind string) {
		err := e.db.InTx(context.Background(), func(ctx context.Context, tx domain.Tx) error {
			return e.notify.Notify(ctx, tx, domain.Notice{StaffID: &staff, Kind: kind, Title: "Dr. Haddad mentioned you"})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	notify(domain.NoticeRecord)
	notify(domain.NoticeAlert)
	if n := e.count(t, "SELECT count(*) FROM notifications WHERE staff_id=$1 AND kind='record'", staff); n != 0 {
		t.Errorf("record notifications %d, want 0", n)
	}
	if n := e.count(t, "SELECT count(*) FROM notifications WHERE staff_id=$1 AND kind='alert'", staff); n != 1 {
		t.Errorf("alerts %d, want 1", n)
	}
	// Own notifications are listed with the node-wide ones; another member does not see them.
	_, mine := c.do("GET", "/notifications", nil)
	_, theirs := e.signedIn(t, admin).do("GET", "/notifications", nil)
	if len(mine["list"].([]any)) != 7 || len(theirs["list"].([]any)) != 6 {
		t.Errorf("mine %d, theirs %d; want 7 and 6", len(mine["list"].([]any)), len(theirs["list"].([]any)))
	}
}

func TestEventsStream(t *testing.T) {
	e := setup(t)
	st, body := e.client(t).do("GET", "/events", nil)
	want(t, st, body, 401, "unauthenticated")

	s := e.signedIn(t, nurse).stream(t)
	s.await(t, "heartbeat", 3*time.Second) // the test server beats every second

	// The node loses its LISTEN connection: the listener reconnects by itself
	// and tells every tab to refetch.
	n := e.count(t, "SELECT count(*) FROM (SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE '%LISTEN saga_events%' AND query NOT LIKE '%pg_terminate_backend%' AND pid <> pg_backend_pid()) x")
	if n == 0 {
		t.Fatal("no LISTEN connection found")
	}
	s.await(t, "sync", 5*time.Second)
	// And it hears events again.
	c := e.signedIn(t, nurse)
	st, body = c.do("PATCH", "/resources/"+e.resourceID(t, "BB-APOS-CAR"), map[string]any{"sub": "Checked"})
	want(t, st, body, 200, "")
	s.await(t, "resource", 2*time.Second)

}
