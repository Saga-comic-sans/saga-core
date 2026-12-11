package seed

import (
	"fmt"
	"slices"
	"testing"
)

// The expected values come from running the formulas of web/src/mocks/seed/network.ts.
func TestMockFormulas(t *testing.T) {
	t.Parallel()
	cases := []struct{ id, name, email, phone string }{
		{"s-haddad", "Dr. Yacine Haddad", "yacine.haddad@chu-alger.dz", "+213 554 16 95 96"},
		{"s-benmansour", "Dr. Houda Benmansour", "houda.benmansour@chu-alger.dz", "+213 556 42 95 44"},
	}
	for _, c := range cases {
		if got := Email(c.name); got != c.email {
			t.Errorf("Email(%q) = %q, want %q", c.name, got, c.email)
		}
		if got := Phone(c.id); got != c.phone {
			t.Errorf("Phone(%q) = %q, want %q", c.id, got, c.phone)
		}
	}
}

// TestMockPatients pins the port of seedPatients() (web/src/mocks/seed/patients.ts):
// the expected rows come from running the mock. A drift in the generator or
// in the order of its calls changes them.
func TestMockPatients(t *testing.T) {
	t.Parallel()
	ps := mockPatients()
	if len(ps) != 242 {
		t.Fatalf("%d patients, want 242", len(ps))
	}
	cases := []struct {
		i                                                       int
		mrn, name, status, ward, bed, dx, blood, cnas, doc, dob string
	}{
		{0, "0042-7781", "Amina Belkacem", "admitted", "Cardio B", "12B", "I10", "O−", "16 8204 1132 47", "s-haddad", "1992-11-15"},
		{10, "0042-7900", "Riad Ouali", "admitted", "Cardio A", "12B", "I20.0", "B+", "13 7324 9097 71", "s-rahmani", "1978-09-15"},
		{64, "0043-7954", "Yacine Taleb", "admitted", "ER bay", "06", "K35.8", "O+", "18 4921 1667 63", "s-cherif", "1962-11-22"},
		{99, "0043-7989", "Selma Saadi", "admitted", "Resus", "05A", "S06.0", "O+", "19 5310 7149 43", "s-cherif", "1989-02-18"},
		{241, "0048-8131", "Rania Ziani", "admitted", "Onco ward", "24", "C18.9", "AB+", "11 5864 6419 74", "s-toumi", "1948-12-10"},
	}
	for _, c := range cases {
		p := ps[c.i]
		dob := fmt.Sprintf("%04d-%02d-%02d", 2026-p.age, p.dobMonth+1, p.dobDay)
		got := []string{p.mrn, p.first + " " + p.last, p.status, p.ward, p.bed, p.dx[0], p.blood, p.cnas, p.attending, dob}
		want := []string{c.mrn, c.name, c.status, c.ward, c.bed, c.dx, c.blood, c.cnas, c.doc, c.dob}
		if !slices.Equal(got, want) {
			t.Errorf("patient %d = %v, want %v", c.i, got, want)
		}
	}
	last := ps[241].vitals
	if last[0].value != "73" || last[1].value != "129/68" || last[3].value != "36.5" {
		t.Errorf("vitals of the last patient = %+v", last)
	}
}
