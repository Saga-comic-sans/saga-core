//go:build integration

package integration

import (
	"context"
	"testing"
)

// TestOnboarding empties the node and runs the whole onboarding: setup, departments, roles, an admin invite, join.
func TestOnboarding(t *testing.T) {
	e := setup(t)
	t.Cleanup(e.seed)
	if _, err := e.pool.Exec(context.Background(), "TRUNCATE staff, invites, roles, departments, node_settings CASCADE"); err != nil {
		t.Fatal(err)
	}
	anon := e.client(t)
	st, b := anon.do("GET", "/setup", nil)
	want(t, st, b, 200, "")
	if b["needed"] != true {
		t.Fatalf("setup status = %v, want needed", b)
	}

	body := map[string]any{
		"hospital": map[string]string{"name": "CHU Blida", "kind": "chu", "city": "Blida", "wilaya": "Blida"},
		"admin": map[string]string{
			"name": "Dr. Imane Kaci", "email": "imane.kaci@chu-blida.dz", "password": "a-long-password", "departmentId": "emergency",
		},
		"departments": []map[string]any{{"id": "emergency", "name": "Emergency", "beds": 40}, {"id": "icu", "name": "Intensive care"}},
	}
	c := e.client(t)
	st, me := c.do("POST", "/setup", body)
	want(t, st, me, 200, "")
	if me["admin"] != true || me["role"] != "Administrator" || me["departmentId"] != "emergency" {
		t.Fatalf("me = %v", me)
	}
	st, b = anon.do("POST", "/setup", body)
	want(t, st, b, 409, "conflict")
	st, b = c.do("GET", "/settings", nil)
	want(t, st, b, 200, "")
	if b["hospitalName"] != "CHU Blida" {
		t.Fatalf("settings = %v", b)
	}

	st, b = c.do("POST", "/departments", map[string]any{"id": "maternity", "name": "Maternity", "beds": 32})
	want(t, st, b, 201, "")
	st, b = c.do("POST", "/departments", map[string]any{"id": "maternity", "name": "Again"})
	want(t, st, b, 409, "conflict")
	st, b = c.do("PATCH", "/departments/maternity", map[string]any{"floor": "Building C"})
	want(t, st, b, 200, "")
	if b["floor"] != "Building C" || b["name"] != "Maternity" {
		t.Fatalf("department = %v", b)
	}
	st, b = c.do("DELETE", "/departments/emergency", nil)
	want(t, st, b, 409, "conflict")
	st, b = c.do("DELETE", "/departments/maternity", nil)
	want(t, st, b, 204, "")

	perms := []map[string]string{{"action": "verify", "objectType": "lab_result", "scope": "hospital"}}
	st, role := c.do("POST", "/roles", map[string]any{"name": "Lab technician", "permissions": perms})
	want(t, st, role, 201, "")
	id := role["id"].(string)
	st, b = c.do("PATCH", "/roles/"+id, map[string]any{"permissions": append(perms, map[string]string{"action": "read", "objectType": "lab_result", "scope": "hospital"})})
	want(t, st, b, 200, "")
	if ps, _ := b["permissions"].([]any); len(ps) != 2 {
		t.Fatalf("role = %v", b)
	}
	st, b = c.do("POST", "/roles", map[string]any{"name": "Bad", "permissions": []map[string]string{{"action": "fly", "objectType": "record", "scope": "hospital"}}})
	if st != 400 && st != 422 {
		t.Fatalf("bad permission: %d %v", st, b)
	}

	st, inv := c.do("POST", "/staff/invites", map[string]any{
		"name": "Omar Ziani", "email": "omar.ziani@chu-blida.dz", "role": "Lab technician", "departmentId": "icu", "admin": true,
	})
	want(t, st, inv, 201, "")
	st, b = c.do("DELETE", "/roles/"+id, nil)
	want(t, st, b, 409, "conflict")
	code, _ := inv["code"].(string)
	omar := e.client(t)
	st, joined := omar.do("POST", "/auth/join", map[string]string{
		"code": code, "name": "Omar Ziani", "departmentId": "icu", "password": "another-long-password",
	})
	want(t, st, joined, 200, "")
	if joined["admin"] != true || joined["role"] != "Lab technician" {
		t.Fatalf("joined = %v", joined)
	}

	// Permissions are enforced: a lab technician holds no patient grant.
	denials := func() (n int) {
		_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_events WHERE action = 'deny' AND actor_name = 'Omar Ziani'").Scan(&n)
		return n
	}
	st, b = omar.do("GET", "/departments/icu/resources", nil)
	want(t, st, b, 403, "forbidden")
	st, b = omar.do("POST", "/workflows", map[string]any{})
	want(t, st, b, 403, "forbidden")
	if n := denials(); n != 2 {
		t.Fatalf("%d audited denials, want 2", n)
	}
	// Department scope: a resource grant on the own department does not reach another one.
	st, b = c.do("PATCH", "/roles/"+id, map[string]any{"permissions": []map[string]string{{"action": "read", "objectType": "resource", "scope": "department"}}})
	want(t, st, b, 200, "")
	st, b = omar.do("GET", "/departments/icu/resources", nil)
	want(t, st, b, 200, "")
	st, b = omar.do("GET", "/departments/emergency/resources", nil)
	want(t, st, b, 403, "forbidden")

	if st, b = anon.do("GET", "/setup", nil); b["needed"] != false {
		t.Fatalf("setup status after onboarding = %d %v", st, b)
	}
}
