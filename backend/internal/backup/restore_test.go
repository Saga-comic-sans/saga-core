package backup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
)

func (h *harness) client(as TLSFiles, to string) backupv1.BackupServiceClient {
	h.t.Helper()
	c, err := (&GRPCDialer{TLS: as, Addr: h.members().Addr}).Client(to)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

func (h *harness) seedOwner(owner string, segs int) (base string) {
	h.t.Helper()
	a := h.nodes[owner]
	stop := h.run(context.Background(), a)
	defer stop()
	h.archive(a, seg(1), []byte("before base"))
	base = BaseName(time.Now(), seg(2))
	h.archive(a, base, []byte("base tar"))
	for i := 2; i < 2+segs; i++ {
		h.archive(a, seg(i), []byte{byte('0' + i)})
	}
	for _, r := range h.members().Placement(owner).Replicas {
		eventually(h.t, r+" holds everything", func() bool { return len(stored(h.nodes[r], owner)) == segs+2 })
	}
	return base
}

func TestOwnerOnlyListAndFetch(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c", "node-d")
	h.seedOwner("node-a", 1)
	replica := h.members().Placement("node-a").Replicas[0]
	var outsider string
	for _, id := range []string{"node-b", "node-c", "node-d"} {
		if !slices.Contains(h.members().Placement("node-a").Replicas, id) {
			outsider = id
		}
	}
	readmitted := h.root.Service(t, "node-a", "backup")
	ok := h.client(TLSFiles{Cert: readmitted.Cert, Key: readmitted.Key, Root: readmitted.Root}, replica)
	if resp, err := ok.ListBackups(context.Background(), &backupv1.ListBackupsRequest{Owner: "node-a"}); err != nil || len(resp.GetEntries()) != 3 {
		t.Fatalf("re-admitted owner with a new intermediate: %v %v", resp, err)
	}
	for _, e := range mustList(t, ok, "node-a") {
		if !e.GetValid() {
			t.Fatalf("%s listed invalid for the re-admitted owner", e.GetName())
		}
	}
	denied := h.client(h.nodes[outsider].files, replica)
	if _, err := denied.ListBackups(context.Background(), &backupv1.ListBackupsRequest{Owner: "node-a"}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("list by non-replica %s: %v", outsider, err)
	}
	stream, err := denied.Fetch(context.Background(), &backupv1.FetchRequest{Owner: "node-a", Kind: backupv1.Kind_KIND_WAL, Name: seg(1)})
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("fetch by non-replica %s: %v", outsider, err)
	}
}

func mustList(t *testing.T, c backupv1.BackupServiceClient, owner string) []*backupv1.Entry {
	t.Helper()
	resp, err := c.ListBackups(context.Background(), &backupv1.ListBackupsRequest{Owner: owner})
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetEntries()
}

func (h *harness) sources(owner string) ([]Source, map[string]backupv1.BackupServiceClient) {
	var out []Source
	m := map[string]backupv1.BackupServiceClient{}
	for _, r := range h.members().Placement(owner).Replicas {
		c := h.client(h.nodes[owner].files, r)
		out = append(out, Source{Node: r, Client: c})
		m[r] = c
	}
	return out, m
}

func TestRestoreFromOneReplica(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	base := h.seedOwner("node-a", 3)
	src, clients := h.sources("node-a")
	plan, err := PlanRestore(context.Background(), "node-a", src[:1])
	if err != nil {
		t.Fatal(err)
	}
	if plan.Base != base || !slices.Equal(plan.WAL, []string{seg(2), seg(3), seg(4)}) {
		t.Fatalf("plan %+v", plan)
	}
	dir := t.TempDir()
	if err := Materialize(context.Background(), plan, clients, h.root.Pool(), h.nodes["node-a"].identity, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "base.tar")); !bytes.Equal(b, []byte("base tar")) {
		t.Fatalf("base decrypted to %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "wal", seg(4))); !bytes.Equal(b, []byte{'4'}) {
		t.Fatalf("wal decrypted to %q", b)
	}
}

func TestRestoreCombinesReplicasAndSkipsTampered(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	h.seedOwner("node-a", 4)
	reps := h.members().Placement("node-a").Replicas
	x, y := h.nodes[reps[0]], h.nodes[reps[1]]
	if err := x.storage.Delete("node-a", KindWAL, seg(3)); err != nil {
		t.Fatal(err)
	}
	if err := y.storage.Delete("node-a", KindWAL, seg(4)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(x.queue.Peers(), "node-a", "wal", seg(5)+CipherExt)
	raw, _ := os.ReadFile(path)
	raw[len(raw)-1] ^= 0xFF
	_ = os.WriteFile(path, raw, 0o600)

	src, clients := h.sources("node-a")
	plan, err := PlanRestore(context.Background(), "node-a", src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{seg(2), seg(3), seg(4), seg(5)}
	if !slices.Equal(plan.WAL, want) {
		t.Fatalf("chain %v, want %v", plan.WAL, want)
	}
	if !slices.Equal(plan.From[seg(3)], []string{y.id}) || !slices.Equal(plan.From[seg(4)], []string{x.id}) || !slices.Equal(plan.From[seg(5)], []string{y.id}) {
		t.Fatalf("sources %v", plan.From)
	}
	if !slices.ContainsFunc(plan.Rejected, func(r Rejected) bool { return r.Holder == x.id && r.File == seg(5) }) {
		t.Fatalf("tampered file not reported: %+v", plan.Rejected)
	}
	if err := Materialize(context.Background(), plan, clients, h.root.Pool(), h.nodes["node-a"].identity, t.TempDir()); err != nil {
		t.Fatalf("restore from combined replicas: %v", err)
	}
}

func TestRestoreDryRunChangesNothing(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	h.seedOwner("node-a", 2)
	src, _ := h.sources("node-a")
	before := map[string][]string{}
	for _, r := range h.members().Placement("node-a").Replicas {
		before[r] = stored(h.nodes[r], "node-a")
	}
	plan, err := PlanRestore(context.Background(), "node-a", src)
	if err != nil || plan.LastWAL != seg(3) {
		t.Fatalf("dry run plan %+v %v", plan, err)
	}
	for r, names := range before {
		if !slices.Equal(stored(h.nodes[r], "node-a"), names) {
			t.Fatalf("planning changed %s", r)
		}
	}
}
