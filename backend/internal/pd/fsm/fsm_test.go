package fsm

import (
	"errors"
	"testing"

	"github.com/hikiuzrx/saga/pkg/json"
)

func apply(t *testing.T, f *FSM, idx uint64, typ string, payload any) error {
	t.Helper()
	c, err := NewCommand(typ, payload)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(c)
	_, err = f.Apply(idx, b)
	return err
}

func TestMembershipCommands(t *testing.T) {
	f := New()
	f.AddMember(1, Member{RaftID: 1, NodeID: "node-a", Addr: "a:7000", CAFingerprint: "fa"}, true)
	f.AddMember(2, Member{RaftID: 2, NodeID: "node-b", Addr: "b:7000", CAFingerprint: "fb"}, false)

	if err := apply(t, f, 3, TypeRenewLease, RenewLease{NodeID: "node-a", RenewedUnixMs: 1000, TTLMs: 500}); err != nil {
		t.Fatal(err)
	}
	if err := apply(t, f, 4, TypeRenewLease, RenewLease{NodeID: "node-a", RenewedUnixMs: 900, TTLMs: 500}); err != nil {
		t.Fatal(err)
	}
	if m, _ := f.Member("node-a"); m.LeaseExpiresUnixMs != 1500 {
		t.Fatalf("lease = %d, want 1500 (never moves back)", m.LeaseExpiresUnixMs)
	}
	if err := apply(t, f, 5, TypeUpdateProfile, UpdateProfile{NodeID: "node-b", Profile: Profile{City: "Oran"}}); err != nil {
		t.Fatal(err)
	}
	if err := apply(t, f, 6, TypeDecommission, Decommission{NodeID: "node-b", NewOwner: "node-a"}); err != nil {
		t.Fatal(err)
	}
	m, _ := f.Member("node-b")
	if who, ok := f.Revoked("fb"); !ok || who != "node-b" || m.Status != StatusRemoved || m.Profile.City != "Oran" {
		t.Fatalf("after decommission: %+v revoked=%v", m, ok)
	}
	if tr := f.Transfers(); len(tr) != 1 || tr[0] != (Transfer{From: "node-b", To: "node-a", Index: 6}) {
		t.Fatalf("transfers = %+v", tr)
	}
	if err := apply(t, f, 7, TypeRenewLease, RenewLease{NodeID: "node-b", RenewedUnixMs: 1, TTLMs: 1}); !errors.Is(err, ErrUnknownMember) {
		t.Fatalf("renew removed member: %v", err)
	}
	if err := apply(t, f, 8, TypeRevoke, Revoke{NodeID: "node-x"}); !errors.Is(err, ErrUnknownMember) {
		t.Fatalf("revoke unknown: %v", err)
	}

	snap, err := f.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := New()
	if err := g.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if _, ok := g.Revoked("fb"); !ok || g.Applied() != 8 || len(g.Transfers()) != 1 {
		t.Fatal("snapshot lost the revocation list, transfers or applied index")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		typ     string
		payload any
	}{
		{"lease without ttl", TypeRenewLease, RenewLease{NodeID: "node-a"}},
		{"decommission to itself", TypeDecommission, Decommission{NodeID: "node-a", NewOwner: "node-a"}},
		{"revoke without node", TypeRevoke, Revoke{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := NewCommand(tt.typ, tt.payload)
			if err := Validate(c); !errors.Is(err, ErrInvalidCommand) {
				t.Fatalf("err = %v, want ErrInvalidCommand", err)
			}
		})
	}
}
