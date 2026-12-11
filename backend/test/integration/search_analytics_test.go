//go:build integration

// Integration tests of ⌘K search, access requests and the analytics endpoints
// (issue #4) against the compose database; see identity_test.go for how to run them.
package integration

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) ids(t *testing.T, sql string, args ...any) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (e *env) peerID(t *testing.T, name string) string {
	return e.str(t, "SELECT id::text FROM peers WHERE name = $1", name)
}

func hits(b map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range b["list"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func group(h []map[string]any, g string) []map[string]any {
	var out []map[string]any
	for _, x := range h {
		if x["group"] == g {
			out = append(out, x)
		}
	}
	return out
}

func TestSearch(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)

	t.Run("patients match a direct SQL check, current department first", func(t *testing.T) {
		e.exec(t, "UPDATE patients SET department_id = 'emergency', ward = 'ER bay' WHERE mrn = $1", featured)
		before := e.count(t, "SELECT count(*) FROM audit_events WHERE action = 'searched'")
		st, b := c.do("GET", "/search?q=amina&dept=cardiology", nil)
		want(t, st, b, 200, "")
		got := group(hits(b), "Patients")
		sqlIDs := e.ids(t, `SELECT id::text FROM patients
			WHERE lower(first_name || ' ' || last_name) LIKE '%amina%' OR mrn ILIKE '%amina%' OR custom->>'cnas' ILIKE '%amina%'
			ORDER BY (department_id = 'cardiology') DESC, last_name, first_name, id LIMIT 4`)
		if len(got) == 0 || len(got) != len(sqlIDs) {
			t.Fatalf("%d patient hits, SQL says %d", len(got), len(sqlIDs))
		}
		for i, h := range got {
			if h["id"] != sqlIDs[i] || h["kind"] != "patient" || h["href"] != "/patients/"+sqlIDs[i] {
				t.Fatalf("hit %d = %v, want patient %s", i, h, sqlIDs[i])
			}
		}
		if dept := e.str(t, "SELECT department_id FROM patients WHERE id = $1", got[0]["id"]); dept != "cardiology" && e.count(t, "SELECT count(*) FROM patients WHERE department_id = 'cardiology' AND lower(first_name) LIKE '%amina%'") > 0 {
			t.Fatalf("first hit is in %s, cardiology matches exist", dept)
		}
		if n := len(group(hits(b), "Records & results")); n == 0 || n > 2 {
			t.Fatalf("%d record hits, want 1 or 2", n)
		}
		if after := e.count(t, "SELECT count(*) FROM audit_events WHERE action = 'searched'"); after != before+1 {
			t.Fatalf("searched rows %d -> %d, want one more", before, after)
		}
		if n := e.count(t, "SELECT count(*) FROM audit_events WHERE action = 'searched' AND target ILIKE '%amina%'"); n != 0 {
			t.Fatal("the query text was stored")
		}
	})

	t.Run("MRN and CNAS match", func(t *testing.T) {
		st, b := c.do("GET", "/search?q="+featured+"&dept=cardiology", nil)
		want(t, st, b, 200, "")
		if got := group(hits(b), "Patients"); len(got) != 1 || !strings.Contains(got[0]["detail"].(string), "MRN "+featured) {
			t.Fatalf("mrn hits = %v", got)
		}
		cnas := e.str(t, "SELECT custom->>'cnas' FROM patients WHERE mrn = $1", featured)
		st, b = c.do("GET", "/search?q="+strings.ReplaceAll(cnas, " ", "%20")+"&dept=cardiology", nil)
		want(t, st, b, 200, "")
		if len(group(hits(b), "Patients")) != 1 {
			t.Fatalf("cnas hits = %v", b)
		}
	})

	t.Run("a short query returns nothing and writes nothing", func(t *testing.T) {
		before := e.auditCount(t)
		st, b := c.do("GET", "/search?q=a&dept=cardiology", nil)
		want(t, st, b, 200, "")
		if len(b["list"].([]any)) != 0 || e.auditCount(t) != before {
			t.Fatalf("got %v", b)
		}
	})

	t.Run("no patient means no audit row", func(t *testing.T) {
		before := e.auditCount(t)
		st, b := c.do("GET", "/search?q=zzzqqq&dept=cardiology", nil)
		want(t, st, b, 200, "")
		if len(hits(b)) != 0 || e.auditCount(t) != before {
			t.Fatalf("got %v", b)
		}
	})

	t.Run("hospitals, resources and workflows", func(t *testing.T) {
		self := e.str(t, "SELECT id::text FROM peers WHERE is_self")
		e.exec(t, `INSERT INTO resources (id, home_peer_id, department_id, code, name, type) VALUES (gen_random_uuid(), $1, 'cardiology', 'VEN-T-01', 'Searchable ventilator', 'equipment'),
			(gen_random_uuid(), $1, 'icu', 'VEN-T-02', 'Searchable ventilator ICU', 'equipment')`, self)
		e.exec(t, `INSERT INTO workflows (id, home_peer_id, code, title, danger, resource_type, response_minutes, defined_by, status)
			VALUES (gen_random_uuid(), $1, 'WF-T-1', 'Searchable transfer', 'high', 'bed', 30, 'test', 'active'),
			       (gen_random_uuid(), $1, 'WF-T-2', 'Searchable archived', 'low', 'bed', 30, 'test', 'archived')`, self)
		st, b := c.do("GET", "/search?q=searchable&dept=cardiology", nil)
		want(t, st, b, 200, "")
		h := hits(b)
		if r := group(h, "Resources"); len(r) != 1 || r[0]["title"] != "Searchable ventilator" {
			t.Fatalf("resources = %v", r)
		}
		if w := group(h, "Workflows"); len(w) != 1 || w[0]["title"] != "Searchable transfer" {
			t.Fatalf("workflows = %v", w)
		}
		st, b = c.do("GET", "/search?q=oran&dept=cardiology", nil)
		want(t, st, b, 200, "")
		if n := group(hits(b), "Across the network"); len(n) != 1 || n[0]["title"] != "CHU Oran" || n[0]["kind"] != "hospital" {
			t.Fatalf("network = %v", n)
		}
	})

	t.Run("copies shared with this node and offline nodes", func(t *testing.T) {
		oran, lag := e.peerID(t, "CHU Oran"), e.peerID(t, "EPH Laghouat")
		e.exec(t, "UPDATE peers SET status = 'offline' WHERE id = $1", lag)
		e.exec(t, "UPDATE patients SET nin = 'NIN-TEST-1' WHERE mrn = $1", featured)
		e.exec(t, `INSERT INTO patients (id, home_peer_id, mrn, nin, first_name, last_name, sex, dob, department_id)
			VALUES (gen_random_uuid(), $1, 'OR-1', 'NIN-TEST-1', 'Amina', 'Belkacem', 'F', '1980-01-01', 'cardiology')`, oran)
		st, b := c.do("GET", "/search?q="+featured+"&dept=cardiology", nil)
		want(t, st, b, 200, "")
		var shared, request bool
		for _, h := range group(hits(b), "Across the network") {
			d := h["detail"].(string)
			shared = shared || (strings.HasPrefix(d, "Shared read-only") && strings.Contains(h["title"].(string), "CHU Oran"))
			request = request || (d == "Request access · offline node" && strings.Contains(h["title"].(string), "EPH Laghouat"))
		}
		if !shared || !request {
			t.Fatalf("shared=%v request=%v in %v", shared, request, b)
		}
	})

	t.Run("sign-in required", func(t *testing.T) {
		st, b := e.client(t).do("GET", "/search?q=amina&dept=cardiology", nil)
		want(t, st, b, 401, "unauthenticated")
	})
}

func TestRequestAccess(t *testing.T) {
	e := setup(t)
	c := e.secure(t, cherif)
	lag, oran := e.peerID(t, "EPH Laghouat"), e.peerID(t, "CHU Oran")
	body := func(h string) map[string]string {
		return map[string]string{"hospitalId": h, "patientRef": "0042-7781", "reason": "Second opinion"}
	}

	t.Run("queued when the peer is offline", func(t *testing.T) {
		e.exec(t, "UPDATE peers SET status = 'offline' WHERE id = $1", lag)
		audit := e.auditCount(t)
		st, b := c.do("POST", "/access-requests", body(lag))
		want(t, st, b, 202, "")
		if b["status"] != "queued" {
			t.Fatalf("body = %v", b)
		}
		id := b["id"].(string)
		if e.count(t, "SELECT count(*) FROM access_requests WHERE id = $1 AND status = 'queued' AND holder_peer_id = $2", id, lag) != 1 {
			t.Fatal("no queued access_requests row")
		}
		if e.count(t, "SELECT count(*) FROM outbox WHERE type = 'access.requested' AND aggregate_id = $1 AND $2::uuid = ANY(to_peer_ids)", id, lag) != 1 {
			t.Fatal("no outbox row")
		}
		if e.auditCount(t) != audit+1 {
			t.Fatal("no audit row")
		}
	})

	t.Run("pending when the peer is online", func(t *testing.T) {
		st, b := c.do("POST", "/access-requests", body(oran))
		want(t, st, b, 202, "")
		if b["status"] != "pending" {
			t.Fatalf("body = %v", b)
		}
	})

	t.Run("errors", func(t *testing.T) {
		before := e.count(t, "SELECT count(*) FROM access_requests")
		st, b := c.do("POST", "/access-requests", map[string]string{"hospitalId": oran, "patientRef": "", "reason": ""})
		want(t, st, b, 422, "validation")
		if _, ok := b["fields"].(map[string]any)["reason"]; !ok {
			t.Fatalf("fields = %v", b)
		}
		st, b = c.do("POST", "/access-requests", body("00000000-0000-7000-8000-000000000000"))
		want(t, st, b, 404, "not_found")
		st, b = c.do("POST", "/access-requests", body(e.str(t, "SELECT id::text FROM peers WHERE is_self")))
		want(t, st, b, 422, "validation")
		st, b = c.do("POST", "/access-requests", "{bad")
		want(t, st, b, 400, "invalid")
		if e.count(t, "SELECT count(*) FROM access_requests") != before {
			t.Fatal("a failed request left a row")
		}
		st, b = e.signedIn(t, cherif).do("POST", "/access-requests", body(oran))
		want(t, st, b, 403, "second_factor_required")
		st, b = e.client(t).do("POST", "/access-requests", body(oran))
		want(t, st, b, 401, "unauthenticated")
	})
}

func fnum(v any) int { return int(v.(float64)) }

func TestAnalytics(t *testing.T) {
	e := setup(t)
	c := e.signedIn(t, nurse)
	self := e.str(t, "SELECT id::text FROM peers WHERE is_self")
	oran := e.peerID(t, "CHU Oran")

	// History the demo data lacks: stays last year and long stays this year.
	e.exec(t, `INSERT INTO patients (id, home_peer_id, mrn, first_name, last_name, sex, dob, department_id, status, admitted_at, discharged_at, diagnosis_code, diagnosis_label)
		SELECT gen_random_uuid(), $1, 'HIST-' || g, 'Hist', 'Patient' || g, 'F', '1970-01-01', 'cardiology', 'discharged',
		       date_trunc('year', now()) - interval '1 year' + (g % 12) * interval '1 month' + interval '3 days',
		       date_trunc('year', now()) - interval '1 year' + (g % 12) * interval '1 month' + (3 + g % 20) * interval '1 day', 'I10', 'Hypertension'
		FROM generate_series(1, 30) g`, self)
	e.exec(t, `INSERT INTO patients (id, home_peer_id, mrn, first_name, last_name, sex, dob, department_id, status, admitted_at, discharged_at, diagnosis_code, diagnosis_label)
		SELECT gen_random_uuid(), $1, 'LONG-' || g, 'Long', 'Stay' || g, 'M', '1960-01-01', 'cardiology', 'discharged',
		       now() - interval '100 days', now() - interval '80 days', 'I50.0', 'Heart failure'
		FROM generate_series(1, 5) g`, self)
	e.exec(t, `INSERT INTO resources (id, home_peer_id, department_id, code, name, type, "group", status) VALUES
		(gen_random_uuid(), $1, 'cardiology', 'B1', 'Bed 1', 'bed', 'Cardio A', 'in-use'),
		(gen_random_uuid(), $1, 'cardiology', 'B2', 'Bed 2', 'bed', 'Cardio A', 'available'),
		(gen_random_uuid(), $1, 'cardiology', 'B3', 'Bed 3', 'bed', 'Cardio B', 'in-use'),
		(gen_random_uuid(), $1, 'cardiology', 'B4', 'Bed 4', 'bed', 'Cardio B', 'in-use')`, self)

	get := func(path string) map[string]any {
		st, b := c.do("GET", path, nil)
		want(t, st, b, 200, "")
		return b
	}
	const window = "department_id = 'cardiology' AND merged_into_id IS NULL AND admitted_at >= now() - interval '30 days' AND admitted_at < date_trunc('day', now()) + interval '1 day'"
	a := get("/departments/cardiology/analytics?period=month")

	t.Run("admissions and average stay", func(t *testing.T) {
		k := a["kpis"].(map[string]any)
		if n := e.count(t, "SELECT count(*) FROM patients WHERE "+window); fnum(k["admissions"]) != n || n == 0 {
			t.Fatalf("admissions = %v, SQL %d", k["admissions"], n)
		}
		var avg float64
		if err := e.pool.QueryRow(context.Background(), "SELECT round((avg(extract(epoch FROM (coalesce(discharged_at, now()) - admitted_at)) / 86400))::numeric, 1)::float8 FROM patients WHERE "+window).Scan(&avg); err != nil {
			t.Fatal(err)
		}
		if got := k["avgStay"].(float64); got < avg-0.11 || got > avg+0.11 {
			t.Fatalf("avgStay = %v, SQL %v", got, avg)
		}
	})

	t.Run("monthly this year against last year", func(t *testing.T) {
		m := a["monthly"].([]any)
		if len(m) != 12 {
			t.Fatalf("%d months", len(m))
		}
		for i, x := range m {
			row := x.(map[string]any)
			ty := e.count(t, "SELECT count(*) FROM patients WHERE department_id = 'cardiology' AND date_trunc('month', admitted_at) = date_trunc('year', now()) + $1 * interval '1 month'", i)
			ly := e.count(t, "SELECT count(*) FROM patients WHERE department_id = 'cardiology' AND date_trunc('month', admitted_at) = date_trunc('year', now()) - interval '1 year' + $1 * interval '1 month'", i)
			if fnum(row["thisYear"]) != ty || fnum(row["lastYear"]) != ly {
				t.Fatalf("month %d = %v, SQL %d / %d", i+1, row, ty, ly)
			}
		}
	})

	t.Run("occupancy and wards", func(t *testing.T) {
		const beds = "FROM resources WHERE department_id = 'cardiology' AND type = 'bed'"
		wards := a["wards"].([]any)
		if n := e.count(t, "SELECT count(DISTINCT regexp_replace(\"group\", '^Beds · ', '')) "+beds); len(wards) != n || n < 2 {
			t.Fatalf("%d wards, SQL %d", len(wards), n)
		}
		for _, x := range wards {
			w := x.(map[string]any)
			grp := " AND regexp_replace(\"group\", '^Beds · ', '') = $1"
			used, total := e.count(t, "SELECT count(*) "+beds+" AND status = 'in-use'"+grp, w["ward"]), e.count(t, "SELECT count(*) "+beds+grp, w["ward"])
			if fnum(w["used"]) != used || fnum(w["total"]) != total {
				t.Fatalf("ward %v, SQL %d/%d", w, used, total)
			}
		}
		used, total := e.count(t, "SELECT count(*) "+beds+" AND status = 'in-use'"), e.count(t, "SELECT count(*) "+beds)
		if want := int(math.Round(float64(used) / float64(total) * 100)); fnum(a["kpis"].(map[string]any)["occupancy"]) != want {
			t.Fatalf("occupancy = %v, SQL %d", a["kpis"], want)
		}
	})

	t.Run("stay histogram", func(t *testing.T) {
		total := 0
		for _, x := range a["stay"].([]any) {
			total += fnum(x.(map[string]any)["count"])
		}
		if total != fnum(a["kpis"].(map[string]any)["admissions"]) || len(a["stay"].([]any)) != 10 {
			t.Fatalf("stay = %v", a["stay"])
		}
		yr := get("/departments/cardiology/analytics?period=year")
		var long int
		for _, x := range yr["stay"].([]any) {
			if r := x.(map[string]any); r["bin"] == "15+" {
				long = fnum(r["count"])
			}
		}
		sql := e.count(t, `SELECT count(*) FROM patients WHERE department_id = 'cardiology' AND admitted_at >= now() - interval '365 days'
			AND coalesce(discharged_at, now()) - admitted_at > interval '14 days'`)
		if long != sql || long == 0 {
			t.Fatalf("15+ = %d, SQL %d", long, sql)
		}
	})

	t.Run("top diagnoses", func(t *testing.T) {
		d := a["diagnoses"].([]any)
		sql := e.ids(t, "SELECT diagnosis_code || ':' || count(*) FROM patients WHERE "+window+" AND diagnosis_code <> '' GROUP BY diagnosis_code ORDER BY count(*) DESC, diagnosis_code LIMIT 5")
		if len(d) != len(sql) || len(d) == 0 {
			t.Fatalf("diagnoses = %v, SQL %v", d, sql)
		}
		for i, x := range d {
			r := x.(map[string]any)
			if got := fmt.Sprintf("%s:%d", r["code"], fnum(r["count"])); got != sql[i] {
				t.Fatalf("diagnosis %d = %s, SQL %s", i, got, sql[i])
			}
		}
	})

	t.Run("flow today", func(t *testing.T) {
		stages := map[string]string{"Waiting": "outpatient", "Triage": "observation", "In treatment": "critical", "Admitted": "admitted", "Discharged": "discharged"}
		for _, x := range a["flow"].([]any) {
			r := x.(map[string]any)
			sql := "SELECT count(*) FROM patients WHERE department_id = 'cardiology' AND status = $1"
			if stages[r["stage"].(string)] == "discharged" {
				sql += " AND discharged_at >= date_trunc('day', now())"
			}
			if n := e.count(t, sql, stages[r["stage"].(string)]); fnum(r["count"]) != n {
				t.Fatalf("flow %v, SQL %d", r, n)
			}
		}
	})

	t.Run("no workflow runs gives empty arrays", func(t *testing.T) {
		if len(a["funnel"].([]any)) != 0 || len(a["byHospital"].([]any)) != 0 {
			t.Fatalf("funnel = %v, byHospital = %v", a["funnel"], a["byHospital"])
		}
		if k := a["kpis"].(map[string]any); fnum(k["requests"]) != 0 || fnum(k["requestsIncoming"]) != 0 {
			t.Fatalf("kpis = %v", k)
		}
	})

	t.Run("requests, funnel and per-hospital", func(t *testing.T) {
		e.exec(t, `INSERT INTO workflows (id, home_peer_id, code, title, danger, resource_type, response_minutes, defined_by, status)
			VALUES ('00000000-0000-7000-8000-0000000000a1', $1, 'WF-A', 'Blood', 'high', 'blood', 10, 'test', 'active')`, oran)
		e.exec(t, `INSERT INTO workflow_runs (id, workflow_id, workflow_version, from_peer_id, to_peer_ids, title, danger, status, due_at, created_at) VALUES
			('00000000-0000-7000-8000-0000000000b1', '00000000-0000-7000-8000-0000000000a1', 1, $1, ARRAY[$2::uuid], 'in', 'high', 'fulfilled', now() + interval '1 hour', now() - interval '1 day'),
			('00000000-0000-7000-8000-0000000000b2', '00000000-0000-7000-8000-0000000000a1', 1, $2, ARRAY[$1::uuid], 'out', 'high', 'pending', now() + interval '1 hour', now() - interval '2 days')`, oran, self)
		e.exec(t, `INSERT INTO run_responses (run_id, peer_id, decision, responder, answered_at) VALUES ('00000000-0000-7000-8000-0000000000b1', $1, 'fulfilled', 'test', now() - interval '23 hours')`, self)
		b := get("/departments/cardiology/analytics?period=month")
		if k := b["kpis"].(map[string]any); fnum(k["requests"]) != 2 || fnum(k["requestsIncoming"]) != 1 {
			t.Fatalf("kpis = %v", k)
		}
		f := b["funnel"].([]any)
		if len(f) != 4 || fnum(f[0].(map[string]any)["count"]) != 1 || fnum(f[1].(map[string]any)["count"]) != 1 || fnum(f[2].(map[string]any)["count"]) != 1 || fnum(f[3].(map[string]any)["count"]) != 1 {
			t.Fatalf("funnel = %v", f)
		}
		h := b["byHospital"].([]any)
		if len(h) != 1 || h[0].(map[string]any)["hospitalId"] != oran || fnum(h[0].(map[string]any)["sent"]) != 1 || fnum(h[0].(map[string]any)["received"]) != 1 {
			t.Fatalf("byHospital = %v", h)
		}
	})

	t.Run("errors", func(t *testing.T) {
		st, b := c.do("GET", "/departments/cardiology/analytics?period=decade", nil)
		want(t, st, b, 422, "validation")
		st, b = c.do("GET", "/departments/nowhere/analytics", nil)
		want(t, st, b, 404, "not_found")
		st, b = e.client(t).do("GET", "/departments/cardiology/analytics", nil)
		want(t, st, b, 401, "unauthenticated")
	})

	t.Run("csv", func(t *testing.T) {
		res, err := c.c.Get(e.srv.URL + "/api/v1/departments/cardiology/analytics.csv?period=year")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		body := string(raw)
		if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") ||
			res.Header.Get("Content-Disposition") != "attachment; filename=saga-cardiology-analytics-year.csv" {
			t.Fatalf("%d %v", res.StatusCode, res.Header)
		}
		for _, section := range []string{"Key figures", "Admissions per month", "Bed occupancy by ward", "Patient flow today", "Length of stay (days)", "Top diagnoses", "Request funnel", "Requests by hospital"} {
			if !strings.Contains(body, section+"\n") {
				t.Fatalf("csv lacks section %q:\n%s", section, body)
			}
		}
		if !strings.Contains(body, "Cardio A,1,2") || !strings.Contains(body, "CHU Oran,1,1") {
			t.Fatalf("csv lacks data:\n%s", body)
		}
		st, b := e.client(t).do("GET", "/departments/cardiology/analytics.csv", nil)
		want(t, st, b, 401, "unauthenticated")
	})
}
