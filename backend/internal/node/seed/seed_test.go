package seed

import "testing"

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
