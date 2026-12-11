//go:build integration

// Integration tests of the patient and record endpoints (issue #6) against the
// compose database; see identity_test.go for how to run them.
package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	stdjson "encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/hikiuzrx/saga/internal/node/api"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const (
	cherif   = "lamia.cherif@chu-alger.dz" // head of Emergency, not an admin
	featured = "0042-7781"                 // Amina Belkacem, shared with CHU Oran
)

// secure signs in and passes the second factor with the demo code.
func (e *env) secure(t *testing.T, email string) *client {
	t.Helper()
	c := e.signedIn(t, email)
	st, b := c.do("GET", "/dev/second-factor", nil)
	want(t, st, b, 200, "")
	st, b = c.do("POST", "/auth/second-factor", map[string]string{"code": b["code"].(string)})
	want(t, st, b, 204, "")
	return c
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *env) str(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return s
}

func (e *env) patientID(t *testing.T, mrn string) string {
	return e.str(t, "SELECT id::text FROM patients WHERE mrn = $1", mrn)
}

func (e *env) hospital(t *testing.T, node string) string {
	return e.str(t, "SELECT id::text FROM peers WHERE node_id = $1", node)
}

// write runs fn and checks it left exactly one audit row (and outbox rows).
func (e *env) write(t *testing.T, outbox int, fn func()) {
	t.Helper()
	a, o := e.auditCount(t), e.count(t, "SELECT count(*) FROM outbox")
	fn()
	if got := e.auditCount(t) - a; got != 1 {
		t.Fatalf("write left %d audit rows, want 1", got)
	}
	if got := e.count(t, "SELECT count(*) FROM outbox") - o; got != outbox {
		t.Fatalf("write left %d outbox rows, want %d", got, outbox)
	}
}

// raw sends body as is and returns the status and the raw response.
func (c *client) raw(method, path, contentType string, body io.Reader) (int, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.e.srv.URL+api.BasePath+path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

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

func upload(field, name string, content []byte) (string, io.Reader) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile(field, name)
	_, _ = part.Write(content)
	_ = w.Close()
	return w.FormDataContentType(), &buf
}

func newPatient(e *env, t *testing.T) map[string]any {
	return map[string]any{
		"firstName": "Nadia", "lastName": "Ferhat", "sex": "F", "dob": "1990-05-24", "bloodType": "A+", "ward": "Cardio A",
		"bed": "09", "attendingId": e.staffID(t, admin), "reason": "chest pain", "allergies": []string{}, "cnas": "",
		"departmentId": "cardiology",
	}
}

func list(b map[string]any, key string) []any {
	l, _ := b[key].([]any)
	return l
}

func TestPatients(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	t.Run("seed matches the mocks", func(t *testing.T) {
		e.seed() // twice in a row: same rows
		if n := e.count(t, "SELECT count(*) FROM patients"); n != 242 {
			t.Fatalf("%d patients, want 242", n)
		}
		if n := e.count(t, "SELECT count(*) FROM patient_columns WHERE department_id = 'cardiology'"); n != 9 {
			t.Fatalf("%d cardiology columns, want 9", n)
		}
		if e.str(t, "SELECT first_name || ' ' || last_name || ' ' || ward || ' ' || bed FROM patients WHERE mrn = $1", featured) != "Amina Belkacem Cardio B 12B" {
			t.Fatal("featured patient differs from the mock")
		}
	})

	t.Run("second factor required", func(t *testing.T) {
		c := e.signedIn(t, nurse)
		id := e.patientID(t, featured)
		for _, r := range []struct{ m, p string }{
			{"GET", "/departments/cardiology/patients"}, {"GET", "/patients/" + id}, {"POST", "/patients"},
			{"PUT", "/patients/" + id + "/record"}, {"GET", "/patients/" + id + "/files"}, {"POST", "/patients/" + id + "/shares"},
			{"GET", "/departments/cardiology/patients.csv"},
		} {
			st, b := c.do(r.m, r.p, map[string]any{})
			want(t, st, b, 403, "second_factor_required")
		}
		st, b := c.do("GET", "/departments/cardiology/columns", nil) // columns need no second factor
		want(t, st, b, 200, "")
	})

	t.Run("presence", func(t *testing.T) {
		id := e.patientID(t, featured)
		beat := func(c *client, editing bool) (int, []map[string]any) {
			st, b := c.raw("PUT", "/patients/"+id+"/presence", "application/json", strings.NewReader(fmt.Sprintf(`{"editing":%t}`, editing)))
			var out []map[string]any
			_ = stdjson.Unmarshal(b, &out)
			return st, out
		}
		haddad, djebbar := e.secure(t, admin), e.secure(t, nurse)
		before := e.auditCount(t)
		if st, others := beat(haddad, false); st != 200 || len(others) != 0 {
			t.Fatalf("first beat %d %v", st, others)
		}
		st, others := beat(djebbar, true)
		if st != 200 || len(others) != 1 || others[0]["name"] != "Dr. Yacine Haddad" || others[0]["editing"] != false {
			t.Fatalf("nurse sees %d %v", st, others)
		}
		if _, others := beat(haddad, false); len(others) != 1 || others[0]["name"] != "Rania Djebbar" || others[0]["editing"] != true {
			t.Fatalf("admin sees %v", others)
		}
		if e.auditCount(t) != before {
			t.Fatal("presence wrote audit rows")
		}
		st, b := haddad.do("PUT", "/patients/"+uuid.New().String()+"/presence", map[string]any{"editing": false})
		want(t, st, b, 404, "not_found")
		st, b = e.signedIn(t, nurse).do("PUT", "/patients/"+id+"/presence", map[string]any{"editing": false})
		want(t, st, b, 403, "second_factor_required")
	})

	t.Run("list: critical tab and search", func(t *testing.T) {
		c := e.secure(t, nurse)
		st, b := c.do("GET", "/departments/cardiology/patients?tab=critical&q=0042&pageSize=100", nil)
		want(t, st, b, 200, "")
		const match = "department_id = 'cardiology' AND (strpos(lower(first_name || ' ' || last_name), '0042') > 0 OR strpos(mrn, '0042') > 0 OR strpos(coalesce(custom->>'cnas', ''), '0042') > 0)"
		crit := e.count(t, "SELECT count(*) FROM patients WHERE status = 'critical' AND "+match)
		if int(b["total"].(float64)) != crit || len(list(b, "rows")) != crit || crit == 0 {
			t.Fatalf("total %v, %d rows, SQL %d", b["total"], len(list(b, "rows")), crit)
		}
		counts := b["counts"].(map[string]any)
		if int(counts["all"].(float64)) != e.count(t, "SELECT count(*) FROM patients WHERE "+match) {
			t.Fatalf("counts.all = %v", counts["all"])
		}
		for _, s := range []string{"admitted", "critical", "observation", "outpatient", "discharged", "transfer"} {
			if int(counts[s].(float64)) != e.count(t, "SELECT count(*) FROM patients WHERE status = $1 AND "+match, s) {
				t.Fatalf("counts.%s = %v", s, counts[s])
			}
		}
		row := list(b, "rows")[0].(map[string]any)
		if _, full := row["recordHtml"]; full || row["status"] != "critical" {
			t.Fatalf("rows are summaries: %v", row)
		}

		st, b = c.do("GET", "/departments/cardiology/patients", nil)
		want(t, st, b, 200, "")
		if first := list(b, "rows")[0].(map[string]any); first["mrn"] != featured || len(list(b, "rows")) != 10 || len(list(b, "wards")) == 0 || len(list(b, "attendings")) == 0 {
			t.Fatalf("default page: first %v, %d rows", first["mrn"], len(list(b, "rows")))
		}
		shared := list(list(b, "rows")[0].(map[string]any), "sharedWith")
		if len(shared) != 1 || shared[0] != e.hospital(t, "node-07") {
			t.Fatalf("sharedWith = %v", shared)
		}
		st, b = c.do("GET", "/departments/cardiology/patients?sort=name&dir=desc&pageSize=3&page=2", nil)
		want(t, st, b, 200, "")
		if len(list(b, "rows")) != 3 {
			t.Fatalf("page 2 = %v", b)
		}
		st, b = c.do("GET", "/departments/cardiology/patients?pageSize=101", nil)
		want(t, st, b, 422, "validation")
		st, b = c.do("GET", "/departments/mars/patients", nil)
		want(t, st, b, 404, "not_found")
		st, b = e.client(t).do("GET", "/departments/cardiology/patients", nil)
		want(t, st, b, 401, "unauthenticated")

		var csv []byte
		e.write(t, 0, func() { st, csv = c.raw("GET", "/departments/cardiology/patients.csv?tab=critical&q=0042", "", nil) })
		if a := e.str(t, "SELECT action FROM audit_events ORDER BY id DESC LIMIT 1"); a != "exported" {
			t.Fatalf("export audit action %q", a)
		}
		lines := strings.Split(strings.TrimSpace(string(csv)), "\n")
		if st != 200 || len(lines) != crit+1 || !strings.Contains(lines[0], "CNAS no.") {
			t.Fatalf("csv %d: %d lines, header %q", st, len(lines), lines[0])
		}
		st, b = c.do("GET", "/departments/mars/patients.csv", nil)
		want(t, st, b, 404, "not_found")
	})

	t.Run("columns: AC-PAT-004.1", func(t *testing.T) {
		e.seed()
		head, n := e.secure(t, admin), e.secure(t, nurse)
		st, b := n.do("GET", "/departments/cardiology/columns", nil)
		want(t, st, b, 200, "")
		if len(list(b, "list")) != 9 {
			t.Fatalf("columns = %v", b)
		}
		st, b = n.do("GET", "/departments/mars/columns", nil)
		want(t, st, b, 404, "not_found")

		col := map[string]any{"label": "CNAS no.", "type": "number", "format": "## #### #### ##", "required": true, "shared": true}
		before := e.auditCount(t)
		st, b = n.do("POST", "/departments/cardiology/columns", col)
		want(t, st, b, 403, "forbidden")
		if e.auditCount(t) != before+1 || e.str(t, "SELECT action FROM audit_events ORDER BY id DESC LIMIT 1") != "deny" {
			t.Fatal("a refused column change leaves one deny row")
		}
		e.write(t, 0, func() {
			st, b = head.do("POST", "/departments/cardiology/columns", col)
			want(t, st, b, 201, "")
		})
		if b["id"] != "cnas-no" || b["required"] != true || b["shared"] != true {
			t.Fatalf("column = %v", b)
		}
		all := e.count(t, "SELECT count(*) FROM patients WHERE department_id = 'cardiology'")
		if e.count(t, "SELECT count(*) FROM patients WHERE department_id = 'cardiology' AND custom ? 'cnas-no' AND custom->'cnas-no' = 'null'::jsonb") != all {
			t.Fatal("every Cardiology patient shows an empty value")
		}
		st, b = head.do("POST", "/patients", newPatient(e, t))
		want(t, st, b, 422, "validation")
		if b["fields"].(map[string]any)["custom.cnas-no"] == nil {
			t.Fatalf("fields = %v", b["fields"])
		}
		e.write(t, 0, func() {
			st, b = head.do("PATCH", "/departments/cardiology/columns/cnas", map[string]any{"required": true})
			want(t, st, b, 200, "")
		})
		st, b = head.do("POST", "/patients", newPatient(e, t))
		want(t, st, b, 422, "validation")
		if b["fields"].(map[string]any)["custom.cnas"] == nil {
			t.Fatalf("fields = %v", b["fields"])
		}

		ch := e.secure(t, cherif)
		st, b = ch.do("POST", "/departments/emergency/columns", map[string]any{"label": "Triage", "type": "select", "options": []string{"red", "green"}})
		want(t, st, b, 201, "")
		st, b = ch.do("POST", "/departments/cardiology/columns", map[string]any{"label": "X", "type": "text"})
		want(t, st, b, 403, "forbidden")
		st, b = head.do("POST", "/departments/cardiology/columns", map[string]any{"label": "", "type": "text"})
		want(t, st, b, 422, "validation")
		st, b = head.do("POST", "/departments/cardiology/columns", "{")
		want(t, st, b, 400, "invalid")
		st, b = head.do("POST", "/departments/mars/columns", map[string]any{"label": "X", "type": "text"})
		want(t, st, b, 404, "not_found")
		st, b = head.do("PATCH", "/departments/cardiology/columns/nope", map[string]any{"visible": false})
		want(t, st, b, 404, "not_found")
		st, b = head.do("PATCH", "/departments/cardiology/columns/cnas", map[string]any{"label": " "})
		want(t, st, b, 422, "validation")
		st, b = head.do("PATCH", "/departments/cardiology/columns/cnas", "{")
		want(t, st, b, 400, "invalid")
		st, b = n.do("PATCH", "/departments/cardiology/columns/cnas", map[string]any{"visible": false})
		want(t, st, b, 403, "forbidden")
		st, b = head.do("DELETE", "/departments/cardiology/columns/mrn", nil)
		want(t, st, b, 400, "invalid")
		st, b = n.do("DELETE", "/departments/cardiology/columns/cnas-no", nil)
		want(t, st, b, 403, "forbidden")
		st, b = head.do("DELETE", "/departments/cardiology/columns/nope", nil)
		want(t, st, b, 404, "not_found")
		e.write(t, 0, func() {
			st, b = head.do("DELETE", "/departments/cardiology/columns/cnas-no", nil)
			want(t, st, b, 204, "")
		})
	})

	t.Run("create and MRN", func(t *testing.T) {
		e.seed()
		c := e.secure(t, nurse)
		var b map[string]any
		e.write(t, 0, func() {
			var st int
			st, b = c.do("POST", "/patients", newPatient(e, t))
			want(t, st, b, 201, "")
		})
		if b["mrn"] != "0003-8000" || b["status"] != "admitted" || b["recordVersion"].(float64) != 1 {
			t.Fatalf("patient = %v %v %v", b["mrn"], b["status"], b["recordVersion"])
		}
		if !strings.HasPrefix(b["recordHtml"].(string), "<h3>Admission note</h3>") || list(b, "events")[0].(map[string]any)["kind"] != "admit" {
			t.Fatalf("record = %v", b["recordHtml"])
		}
		var wg sync.WaitGroup
		mrns := make([]string, 5)
		for i := range mrns {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, b := c.do("POST", "/patients", newPatient(e, t))
				mrns[i], _ = b["mrn"].(string)
			}()
		}
		wg.Wait()
		seen := map[string]bool{}
		for _, m := range mrns {
			if m == "" || seen[m] {
				t.Fatalf("concurrent admissions got %v", mrns)
			}
			seen[m] = true
		}
		bad := newPatient(e, t)
		bad["sex"] = "X"
		st, b2 := c.do("POST", "/patients", bad)
		want(t, st, b2, 422, "validation")
		st, b2 = c.do("POST", "/patients", "{")
		want(t, st, b2, 400, "invalid")
	})

	t.Run("import", func(t *testing.T) {
		e.seed()
		c := e.secure(t, nurse)
		rows := make([]map[string]any, 10)
		for i := range rows {
			rows[i] = newPatient(e, t)
		}
		rows[3]["dob"] = "not a date"
		before := e.count(t, "SELECT count(*) FROM patients")
		st, b := c.do("POST", "/patients/import", rows)
		want(t, st, b, 422, "validation")
		if f := b["fields"].(map[string]any); len(f) != 1 || f["rows.3.dob"] == nil {
			t.Fatalf("fields = %v", f)
		}
		if e.count(t, "SELECT count(*) FROM patients") != before {
			t.Fatal("a bad row must create nothing")
		}
		rows[3]["dob"] = "1971-02-03"
		e.write(t, 0, func() {
			st, b = c.do("POST", "/patients/import", rows)
			want(t, st, b, 201, "")
		})
		if len(list(b, "list")) != 10 || e.count(t, "SELECT count(*) FROM patients") != before+10 {
			t.Fatal("10 patients exist after the fix")
		}
		st, b = c.do("POST", "/patients/import", make([]map[string]any, 501))
		want(t, st, b, 422, "validation")
		st, b = c.do("POST", "/patients/import", "{")
		want(t, st, b, 400, "invalid")
	})

	t.Run("get and update", func(t *testing.T) {
		e.seed()
		c := e.secure(t, nurse)
		id := e.patientID(t, featured)
		e.write(t, 0, func() {
			st, b := c.do("GET", "/patients/"+id, nil)
			want(t, st, b, 200, "")
			v := list(b, "versions")
			if len(v) != 4 || v[0].(map[string]any)["label"] != "v14 · live" || v[1].(map[string]any)["label"] != "v13" {
				t.Fatalf("versions = %v", v)
			}
			if len(list(b, "vitals")) != 4 || len(list(b, "medications")) != 4 || len(list(b, "comments")) != 1 || b["recordVersion"].(float64) != 14 {
				t.Fatalf("record = %v", b)
			}
			if sh := list(b, "shares"); len(sh) != 1 || sh[0].(map[string]any)["purpose"] != "Second opinion" {
				t.Fatalf("shares = %v", sh)
			}
		})
		if e.count(t, "SELECT count(*) FROM audit_events WHERE action = 'read' AND object_type = 'patient' AND object_id = $1", id) != 1 {
			t.Fatal("a record read leaves an audit row naming the patient")
		}
		st, b := c.do("GET", "/patients/01a263f6-a229-7a35-89f2-462762179132", nil)
		want(t, st, b, 404, "not_found")

		st, b = c.doIfMatch("PATCH", "/patients/"+id, 7, map[string]any{"ward": "Cardio A"})
		want(t, st, b, 409, "conflict")
		e.write(t, 0, func() {
			st, b = c.doIfMatch("PATCH", "/patients/"+id, 1, map[string]any{"ward": "Cardio A", "custom": map[string]any{"cnas": "11 1111 1111 11"}})
			want(t, st, b, 200, "")
		})
		if b["version"].(float64) != 2 || b["ward"] != "Cardio A" || b["cnas"] != "11 1111 1111 11" {
			t.Fatalf("patched = %v %v %v", b["version"], b["ward"], b["cnas"])
		}
		st, b = c.doIfMatch("PATCH", "/patients/"+id, 1, map[string]any{"ward": "Cardio B"})
		want(t, st, b, 409, "conflict")
		st, b = c.do("PATCH", "/patients/"+id, map[string]any{"status": "asleep"})
		want(t, st, b, 422, "validation")
		st, b = c.do("PATCH", "/patients/"+id, "{")
		want(t, st, b, 400, "invalid")
		st, b = c.do("PATCH", "/patients/01a263f6-a229-7a35-89f2-462762179132", map[string]any{"ward": "X"})
		want(t, st, b, 404, "not_found")
	})

	t.Run("record versions, sign and restore", func(t *testing.T) {
		e.seed()
		a, n := e.secure(t, admin), e.secure(t, nurse)
		id := e.patientID(t, featured)
		v14 := e.str(t, "SELECT id::text FROM record_versions WHERE patient_id = $1 AND number = 14", id)
		var b map[string]any
		e.write(t, 0, func() {
			var st int
			st, b = a.do("PUT", "/patients/"+id+"/record", map[string]any{"baseVersion": 14, "html": `<p>new <img src=x onerror=alert(1)>notes</p>`})
			want(t, st, b, 200, "")
		})
		if b["version"].(float64) != 15 || b["savedAt"] == nil {
			t.Fatalf("first save = %v", b)
		}
		if e.str(t, "SELECT html FROM record_versions WHERE patient_id = $1 AND number = 15", id) != "<p>new notes</p>" {
			t.Fatal("html is sanitised on the server")
		}
		st, b := n.do("PUT", "/patients/"+id+"/record", map[string]any{"baseVersion": 14, "html": "<p>late</p>"})
		want(t, st, b, 409, "conflict")
		e.write(t, 0, func() {
			st, b = a.do("POST", "/patients/"+id+"/record/sign", nil)
			want(t, st, b, 200, "")
		})
		if b["signed"] != true || b["label"] != "v15 · live" {
			t.Fatalf("signed = %v", b)
		}
		st, b = a.do("POST", "/patients/"+id+"/record/sign", nil)
		want(t, st, b, 409, "conflict")
		st, b = a.do("PUT", "/patients/"+id+"/record", map[string]any{"baseVersion": 15, "html": "<p>x</p>"})
		want(t, st, b, 409, "conflict")
		e.write(t, 0, func() {
			st, b = a.do("POST", "/patients/"+id+"/record/versions/"+v14+"/restore", nil)
			want(t, st, b, 200, "")
		})
		if b["version"].(float64) != 16 {
			t.Fatalf("restore = %v", b)
		}
		_, p := a.do("GET", "/patients/"+id, nil)
		if p["recordVersion"].(float64) != 16 || p["recordSigned"] != false || !strings.Contains(p["recordHtml"].(string), "Clinical notes") {
			t.Fatalf("live after restore = %v %v", p["recordVersion"], p["recordSigned"])
		}
		st, b = a.do("POST", "/patients/"+id+"/record/versions/01a263f6-a229-7a35-89f2-462762179132/restore", nil)
		want(t, st, b, 404, "not_found")
		st, b = a.do("PUT", "/patients/"+id+"/record", "{")
		want(t, st, b, 400, "invalid")
		st, b = a.doIfMatch("PUT", "/patients/"+id+"/record", 3, map[string]any{"baseVersion": 16, "html": "<p>x</p>"})
		want(t, st, b, 409, "conflict")
		st, b = a.do("PUT", "/patients/01a263f6-a229-7a35-89f2-462762179132/record", map[string]any{"baseVersion": 1, "html": ""})
		want(t, st, b, 404, "not_found")
		st, b = a.do("POST", "/patients/01a263f6-a229-7a35-89f2-462762179132/record/sign", nil)
		want(t, st, b, 404, "not_found")
	})

	t.Run("comments", func(t *testing.T) {
		e.seed()
		a := e.secure(t, admin)
		id := e.patientID(t, featured)
		nurseID := e.staffID(t, nurse)
		var b map[string]any
		e.write(t, 0, func() {
			var st int
			st, b = a.do("POST", "/patients/"+id+"/comments", map[string]any{"body": "@Rania Djebbar please recheck the BP", "section": "Clinical notes"})
			want(t, st, b, 201, "")
		})
		if m := list(b, "mentions"); len(m) != 1 || m[0] != nurseID {
			t.Fatalf("mentions = %v", b["mentions"])
		}
		if e.count(t, "SELECT count(*) FROM notifications WHERE staff_id = $1 AND kind = 'record' AND href = $2", nurseID, "/patients/"+id) != 1 {
			t.Fatal("a mention leaves one notification")
		}
		cid := b["id"].(string)
		st, b := a.do("POST", "/patients/"+id+"/comments", map[string]any{"body": "done", "section": "Clinical notes", "parentId": cid})
		want(t, st, b, 201, "")
		_, p := a.do("GET", "/patients/"+id, nil)
		found := false
		for _, c := range list(p, "comments") {
			if c := c.(map[string]any); c["id"] == cid && len(list(c, "replies")) == 1 {
				found = true
			}
		}
		if !found {
			t.Fatal("the reply is listed under its comment")
		}
		st, b = a.do("POST", "/patients/"+id+"/comments", map[string]any{"body": "x", "section": "", "parentId": "01a263f6-a229-7a35-89f2-462762179132"})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/comments", map[string]any{"body": " ", "section": ""})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/comments", "{")
		want(t, st, b, 400, "invalid")
		st, b = a.do("POST", "/patients/01a263f6-a229-7a35-89f2-462762179132/comments", map[string]any{"body": "x", "section": ""})
		want(t, st, b, 404, "not_found")
		e.write(t, 0, func() {
			st, b = a.do("PATCH", "/patients/"+id+"/comments/"+cid, map[string]any{"resolved": true})
			want(t, st, b, 200, "")
		})
		if b["resolved"] != true {
			t.Fatalf("comment = %v", b)
		}
		st, b = a.do("PATCH", "/patients/"+id+"/comments/01a263f6-a229-7a35-89f2-462762179132", map[string]any{"resolved": true})
		want(t, st, b, 404, "not_found")
		st, b = a.do("PATCH", "/patients/"+id+"/comments/"+cid, "{")
		want(t, st, b, 400, "invalid")
		st, b = a.do("PATCH", "/patients/"+id+"/comments/"+cid, map[string]any{"resolved": "yes"})
		want(t, st, b, 400, "invalid")
	})

	t.Run("vitals and medications", func(t *testing.T) {
		e.seed()
		a := e.secure(t, admin)
		id := e.patientID(t, featured)
		alerts := e.count(t, "SELECT count(*) FROM notifications WHERE kind = 'alert'")
		e.write(t, 0, func() {
			st, b := a.do("POST", "/patients/"+id+"/vitals", map[string]any{"label": "SpO₂", "value": "86", "unit": "%", "range": "≥ 95", "state": "critical"})
			want(t, st, b, 201, "")
		})
		if e.count(t, "SELECT count(*) FROM notifications WHERE kind = 'alert'") != alerts+1 {
			t.Fatal("a critical vital leaves an alert")
		}
		_, p := a.do("GET", "/patients/"+id, nil)
		for _, v := range list(p, "vitals") {
			if v := v.(map[string]any); v["label"] == "SpO₂" && v["value"] != "86" {
				t.Fatalf("latest vital per label: %v", v)
			}
		}
		if len(list(p, "vitals")) != 4 {
			t.Fatalf("vitals = %v", p["vitals"])
		}
		st, b := a.do("POST", "/patients/"+id+"/vitals", map[string]any{"label": "HR", "value": "80", "unit": "", "range": "", "state": "fine"})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/vitals", "{")
		want(t, st, b, 400, "invalid")
		st, b = a.do("POST", "/patients/01a263f6-a229-7a35-89f2-462762179132/vitals", map[string]any{"label": "HR", "value": "80", "unit": "", "range": "", "state": "normal"})
		want(t, st, b, 404, "not_found")

		e.write(t, 0, func() {
			st, b = a.do("POST", "/patients/"+id+"/medications", map[string]any{"name": "Bisoprolol", "dose": "5 mg", "frequency": "Once daily", "prescribedBy": "", "since": ""})
			want(t, st, b, 201, "")
		})
		if e.count(t, "SELECT count(*) FROM medications WHERE patient_id = $1 AND name = 'Bisoprolol' AND stopped_at IS NULL", id) != 1 ||
			e.str(t, "SELECT text FROM record_events WHERE patient_id = $1 ORDER BY at DESC, id DESC LIMIT 1", id) != "changed Bisoprolol from 2.5 mg to 5 mg" {
			t.Fatal("a dose change stops the old row and says changed X from A to B")
		}
		st, b = a.do("POST", "/patients/"+id+"/medications", map[string]any{"name": "X", "dose": "", "frequency": "", "prescribedBy": "", "since": ""})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/medications", "{")
		want(t, st, b, 400, "invalid")
		st, b = a.do("POST", "/patients/01a263f6-a229-7a35-89f2-462762179132/medications", map[string]any{"name": "X", "dose": "1", "frequency": "1", "prescribedBy": "", "since": ""})
		want(t, st, b, 404, "not_found")
	})

	t.Run("files", func(t *testing.T) {
		e.seed()
		a := e.secure(t, admin)
		id := e.patientID(t, featured)
		content := []byte("ECG 18:00, sinus rhythm")
		var st int
		var b map[string]any
		e.write(t, 0, func() {
			ct, body := upload("file", "../../etc/ecg.txt", content)
			st, raw := a.raw("POST", "/patients/"+id+"/files", ct, body)
			_ = stdjson.Unmarshal(raw, &b)
			want(t, st, b, 201, "")
		})
		sum := sha256.Sum256(content)
		var stored []byte
		var path string
		if err := e.pool.QueryRow(ctx, "SELECT sha256, path FROM files WHERE id = $1", b["id"]).Scan(&stored, &path); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(stored, sum[:]) || strings.Contains(path, "ecg") || b["name"] != "ecg.txt" {
			t.Fatalf("file row: name %v path %s", b["name"], path)
		}
		st, b = a.do("GET", "/patients/"+id+"/files", nil)
		want(t, st, b, 200, "")
		if len(list(b, "list")) != 1 {
			t.Fatalf("files = %v", b)
		}
		fid := list(b, "list")[0].(map[string]any)["id"].(string)
		e.write(t, 0, func() {
			st, got := a.raw("GET", "/files/"+fid, "", nil)
			if st != 200 || !bytes.Equal(got, content) {
				t.Fatalf("download %d %q", st, got)
			}
		})
		if e.str(t, "SELECT action FROM audit_events ORDER BY id DESC LIMIT 1") != "read" {
			t.Fatal("a download is audited as a read")
		}
		ct, body := upload("other", "x.txt", content)
		st, raw := a.raw("POST", "/patients/"+id+"/files", ct, body)
		if st != 422 {
			t.Fatalf("no file part: %d %s", st, raw)
		}
		ct, body = upload("file", "big.bin", make([]byte, 21<<20))
		if st, raw = a.raw("POST", "/patients/"+id+"/files", ct, body); st != 422 {
			t.Fatalf("21 MiB: %d %s", st, raw)
		}
		if st, raw = a.raw("POST", "/patients/"+id+"/files", "multipart/form-data", strings.NewReader("x")); st != 400 {
			t.Fatalf("malformed multipart: %d %s", st, raw)
		}
		ct, body = upload("file", "x.txt", content)
		if st, _ = a.raw("POST", "/patients/01a263f6-a229-7a35-89f2-462762179132/files", ct, body); st != 404 {
			t.Fatalf("unknown patient: %d", st)
		}
		st, b = a.do("GET", "/patients/01a263f6-a229-7a35-89f2-462762179132/files", nil)
		want(t, st, b, 404, "not_found")
		st, b = a.do("GET", "/files/01a263f6-a229-7a35-89f2-462762179132", nil)
		want(t, st, b, 404, "not_found")
	})

	t.Run("shares: AC-REC-010.1", func(t *testing.T) {
		e.seed()
		a := e.secure(t, admin)
		id := e.patientID(t, "0042-7790") // no share in the mock
		oran, self := e.hospital(t, "node-07"), e.hospital(t, "node-03")
		_, err := e.pool.Exec(ctx, `INSERT INTO shares (id, patient_id, peer_id, purpose, granted_at, expires_at)
			VALUES ('01a263f6-a229-7a35-89f2-462762179132', $1, $2, 'Second opinion', now() - interval '8 days', now() - interval '1 day')`, id, oran)
		if err != nil {
			t.Fatal(err)
		}
		_, p := a.do("GET", "/patients/"+id, nil)
		if len(list(p, "sharedWith")) != 0 || len(list(p, "shares")) != 0 {
			t.Fatalf("an expired share is not listed: %v", p["sharedWith"])
		}
		st, b := a.do("POST", "/patients/"+id+"/shares", map[string]any{"hospitalId": oran, "purpose": ""})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/shares", map[string]any{"hospitalId": oran, "purpose": "x", "expiresAt": "2099-01-01T00:00:00Z"})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/shares", map[string]any{"hospitalId": self, "purpose": "x"})
		want(t, st, b, 422, "validation")
		st, b = a.do("POST", "/patients/"+id+"/shares", map[string]any{"hospitalId": "01a263f6-a229-7a35-89f2-462762179132", "purpose": "x"})
		want(t, st, b, 404, "not_found")
		st, b = a.do("POST", "/patients/"+id+"/shares", "{")
		want(t, st, b, 400, "invalid")
		e.write(t, 1, func() {
			st, b = a.do("POST", "/patients/"+id+"/shares", map[string]any{"hospitalId": oran, "purpose": "Second opinion"})
			want(t, st, b, 201, "")
		})
		if sw := list(b, "sharedWith"); len(sw) != 1 || sw[0] != oran {
			t.Fatalf("sharedWith = %v", sw)
		}
		var typ, data string
		if err := e.pool.QueryRow(ctx, "SELECT type, data::text FROM outbox ORDER BY created_at DESC LIMIT 1").Scan(&typ, &data); err != nil {
			t.Fatal(err)
		}
		if typ != "share.granted" || !strings.Contains(data, `"cnas"`) || strings.Contains(data, "recordHtml") || strings.Contains(data, "phone") {
			t.Fatalf("outbox %s %s", typ, data)
		}
		shareID := list(b, "shares")[0].(map[string]any)["id"].(string)
		e.write(t, 1, func() {
			st, b = a.do("DELETE", "/patients/"+id+"/shares/"+shareID, nil)
			want(t, st, b, 204, "")
		})
		_, p = a.do("GET", "/patients/"+id, nil)
		if len(list(p, "sharedWith")) != 0 || e.str(t, "SELECT type FROM outbox ORDER BY created_at DESC LIMIT 1") != "share.revoked" {
			t.Fatalf("after revoke: %v", p["sharedWith"])
		}
		st, b = a.do("DELETE", "/patients/"+id+"/shares/"+shareID, nil)
		want(t, st, b, 404, "not_found")
		st, b = a.do("DELETE", "/patients/01a263f6-a229-7a35-89f2-462762179132/shares/"+shareID, nil)
		want(t, st, b, 404, "not_found")
	})

	t.Run("audit chain stays valid", func(t *testing.T) {
		st, b := e.signedIn(t, admin).do("GET", "/audit/verify", nil)
		want(t, st, b, 200, "")
		if b["valid"] != true {
			t.Fatalf("verify = %v", b)
		}
	})
}
