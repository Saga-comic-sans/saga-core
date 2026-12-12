package domain_test

import (
	"testing"

	"github.com/hikiuzrx/saga/internal/node/domain"
)

func TestActorCan(t *testing.T) {
	t.Parallel()
	nurse := domain.Actor{DepartmentID: "icu", Grants: []domain.Grant{{Action: "read", ObjectType: "record", Scope: "department"}}}
	chief := domain.Actor{DepartmentID: "icu", Grants: []domain.Grant{
		{Action: "read", ObjectType: "record", Scope: "hospital"},
		{Action: "share", ObjectType: "record", Scope: "network"},
	}}
	cases := []struct {
		name    string
		a       domain.Actor
		action  string
		depts   []string
		network bool
		want    bool
	}{
		{"own department", nurse, "read", []string{"icu"}, false, true},
		{"no target department", nurse, "read", nil, false, true},
		{"other department", nurse, "read", []string{"cardiology"}, false, false},
		{"one of many outside", nurse, "read", []string{"icu", "cardiology"}, false, false},
		{"action not granted", nurse, "verify", []string{"icu"}, false, false},
		{"hospital scope", chief, "read", []string{"cardiology"}, false, true},
		{"network needs network", chief, "read", []string{"icu"}, true, false},
		{"network granted", chief, "share", []string{"cardiology"}, true, true},
		{"no grants", domain.Actor{DepartmentID: "icu"}, "read", []string{"icu"}, false, false},
	}
	for _, c := range cases {
		if got := c.a.Can(c.action, "record", c.depts, c.network); got != c.want {
			t.Errorf("%s: Can = %v, want %v", c.name, got, c.want)
		}
	}
}
