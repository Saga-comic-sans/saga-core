package cluster

import (
	"context"
	"crypto/x509"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

type fakeStore struct {
	rows      map[string]string
	transfers map[uint64]bool
	applied   int
}

func (f *fakeStore) ReconcilePeers(_ context.Context, self string, ms []Member, _ time.Time) (int, error) {
	n := 0
	for _, m := range ms {
		if m.NodeID == self {
			continue
		}
		want := "removed"
		if m.Active() {
			want = "online"
			if m.Down {
				want = "offline"
			}
		}
		if f.rows[m.NodeID] != want {
			f.rows[m.NodeID] = want
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) ApplyTransfer(_ context.Context, t Transfer, _ time.Time) (bool, int, error) {
	if f.transfers[t.Index] {
		return false, 0, nil
	}
	f.transfers[t.Index] = true
	f.applied++
	return true, 3, nil
}

type fakeConsumers struct{ names map[string]bool }

func (f *fakeConsumers) List(context.Context) ([]string, error) {
	return slices.Sorted(maps.Keys(f.names)), nil
}
func (f *fakeConsumers) Ensure(_ context.Context, p string) error { f.names[p] = true; return nil }
func (f *fakeConsumers) Delete(_ context.Context, p string) error { delete(f.names, p); return nil }

type fakeLinks struct{ running map[string]string }

func (f *fakeLinks) Start(p, url string) bool {
	if f.running[p] == url {
		return false
	}
	f.running[p] = url
	return true
}

func (f *fakeLinks) Stop(p string) bool {
	_, ok := f.running[p]
	delete(f.running, p)
	return ok
}

func (f *fakeLinks) Running() map[string]string { return f.running }

type fakeUsers struct {
	last   []string
	writes int
}

func (f *fakeUsers) Write(peers []string) (bool, error) {
	if slices.Equal(f.last, peers) && f.writes > 0 {
		return false, nil
	}
	f.last = append([]string(nil), peers...)
	f.writes++
	return true, nil
}

type rig struct {
	store *fakeStore
	cons  *fakeConsumers
	links *fakeLinks
	users *fakeUsers
	r     *Reconciler
}

func newRig() *rig {
	g := &rig{
		store: &fakeStore{rows: map[string]string{}, transfers: map[uint64]bool{}},
		cons:  &fakeConsumers{names: map[string]bool{}},
		links: &fakeLinks{running: map[string]string{}},
		users: &fakeUsers{},
	}
	g.r = NewReconciler(ReconcilerConfig{
		Self: "node-a", Peers: g.store, Consumers: g.cons, Links: g.links, Users: g.users,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return g
}

func member(id, status string, down bool) Member {
	return Member{NodeID: id, Status: status, Down: down, NATSURL: "tls://nats." + id + ".saga:4222"}
}

func snap(ms ...Member) Snapshot { return Snapshot{Members: ms, Revoked: map[string]string{}} }

func TestReconcileIsIdempotent(t *testing.T) {
	g := newRig()
	s := snap(member("node-a", StatusApproved, false), member("node-b", StatusApproved, false), member("node-c", StatusApproved, false))
	s.Transfers = []Transfer{{From: "node-x", To: "node-a", Index: 7}}
	first, err := g.r.Reconcile(context.Background(), s)
	if err != nil || first == 0 {
		t.Fatalf("first reconcile: %d changes, %v", first, err)
	}
	second, err := g.r.Reconcile(context.Background(), s)
	if err != nil || second != 0 {
		t.Fatalf("second reconcile on the same snapshot: %d changes, %v; want 0", second, err)
	}
	if !g.cons.names["node-b"] || !g.cons.names["node-c"] || g.cons.names["node-a"] {
		t.Fatalf("consumers = %v, want to-node-b and to-node-c only", g.cons.names)
	}
	if len(g.links.running) != 2 || !slices.Equal(g.users.last, []string{"node-b", "node-c"}) {
		t.Fatalf("links %v users %v", g.links.running, g.users.last)
	}
	if g.store.applied != 1 {
		t.Fatalf("transfer applied %d times, want once", g.store.applied)
	}
}

func TestReconcileDownKeepsConsumers(t *testing.T) {
	g := newRig()
	up := snap(member("node-b", StatusApproved, false))
	if _, err := g.r.Reconcile(context.Background(), up); err != nil {
		t.Fatal(err)
	}
	if _, err := g.r.Reconcile(context.Background(), snap(member("node-b", StatusApproved, true))); err != nil {
		t.Fatal(err)
	}
	if !g.cons.names["node-b"] || g.links.running["node-b"] == "" || g.store.rows["node-b"] != "offline" {
		t.Fatalf("down member lost its consumer or link: consumers %v links %v row %s", g.cons.names, g.links.running, g.store.rows["node-b"])
	}
	n, err := g.r.Reconcile(context.Background(), up)
	if err != nil || n != 1 {
		t.Fatalf("back up: %d changes (%v), want only the peers row", n, err)
	}
}

func TestReconcileRevokedOrRemoved(t *testing.T) {
	for _, status := range []string{StatusRevoked, StatusRemoved} {
		t.Run(status, func(t *testing.T) {
			g := newRig()
			if _, err := g.r.Reconcile(context.Background(), snap(member("node-b", StatusApproved, false), member("node-c", StatusApproved, false))); err != nil {
				t.Fatal(err)
			}
			if _, err := g.r.Reconcile(context.Background(), snap(member("node-b", StatusApproved, false), member("node-c", status, false))); err != nil {
				t.Fatal(err)
			}
			if g.cons.names["node-c"] || g.links.running["node-c"] != "" || g.store.rows["node-c"] != "removed" {
				t.Fatalf("%s member kept: consumers %v links %v row %s", status, g.cons.names, g.links.running, g.store.rows["node-c"])
			}
			if !slices.Equal(g.users.last, []string{"node-b"}) || !g.cons.names["node-b"] {
				t.Fatalf("node-b affected: users %v consumers %v", g.users.last, g.cons.names)
			}
		})
	}
}

func TestReconcileEmptySnapshotDeletesNothing(t *testing.T) {
	g := newRig()
	g.cons.names["node-b"] = true
	if _, err := g.r.Reconcile(context.Background(), snap()); err != nil {
		t.Fatal(err)
	}
	if !g.cons.names["node-b"] {
		t.Fatal("a member missing from the snapshot must not lose its consumer")
	}
}

func TestWatcherCacheAndSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cluster", "members.json")
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	var seen []int
	w := NewWatcher(WatcherConfig{Self: "node-a", CachePath: path, Now: func() time.Time { return now }, OnChange: func(s Snapshot) { seen = append(seen, len(s.Members)) }})
	if err := w.LoadCache(); err != nil || w.State().Source != SourceNone {
		t.Fatalf("no cache yet: %v %+v", err, w.State())
	}
	s := snap(member("node-a", StatusApproved, false), member("node-b", StatusApproved, false))
	s.ReceivedAt, s.AppliedIndex = now, 42
	w.apply(s)
	if st := w.State(); st.Source != SourcePD || st.AppliedIndex != 42 {
		t.Fatalf("after a pd snapshot: %+v", st)
	}

	now = now.Add(90 * time.Second)
	w2 := NewWatcher(WatcherConfig{Self: "node-a", CachePath: path, Now: func() time.Time { return now }})
	if err := w2.LoadCache(); err != nil {
		t.Fatal(err)
	}
	st := w2.State()
	if st.Source != SourceCache || st.Members != 2 || st.AgeSeconds != 90 {
		t.Fatalf("restart from cache: %+v", st)
	}
	if !slices.Equal(seen, []int{2}) {
		t.Fatalf("OnChange calls = %v", seen)
	}
}

func TestWatcherRevocation(t *testing.T) {
	leaf, inter, root := &x509.Certificate{Raw: []byte("leaf")}, &x509.Certificate{Raw: []byte("node-c ca")}, &x509.Certificate{Raw: []byte("root")}
	s := snap()
	s.Revoked[Fingerprint(inter)] = "node-c"
	w := NewStatic(s)
	if err := w.CheckRevocation([]*x509.Certificate{leaf, inter, root}); err == nil {
		t.Fatal("revoked intermediate accepted")
	}
	other := &x509.Certificate{Raw: []byte("node-b ca")}
	if err := w.CheckRevocation([]*x509.Certificate{leaf, other, root}); err != nil {
		t.Fatalf("node-b rejected: %v", err)
	}
}

func TestWatcherNoQuorumKeepsCache(t *testing.T) {
	w := NewWatcher(WatcherConfig{Self: "node-a"})
	good := snap(member("node-a", StatusApproved, false), member("node-b", StatusApproved, false))
	good.AppliedIndex = 10
	w.apply(good)
	stale := snap(member("node-a", StatusApproved, false))
	stale.AppliedIndex = 11
	w.noQuorum(stale)
	got, _ := w.Snapshot()
	if st := w.State(); st.Source != SourceCache || got.AppliedIndex != 10 {
		t.Fatalf("no quorum: source %s, applied %d; want cache at 10", st.Source, got.AppliedIndex)
	}
	w.apply(stale)
	if w.State().Source != SourcePD {
		t.Fatal("quorum back: source should be pd")
	}
}
