package backup

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"filippo.io/age"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	"github.com/hikiuzrx/saga/internal/node/cluster"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/internal/platform/sigs"
	"github.com/hikiuzrx/saga/internal/platform/testpki"
)

type testNode struct {
	id       string
	files    TLSFiles
	identity *age.X25519Identity
	queue    Queue
	storage  *FS
	server   *Server
	agent    *Agent
	grpc     *grpc.Server
	addr     string
	lis      net.Listener
}

type harness struct {
	t        *testing.T
	root     *testpki.CA
	snap     atomic.Pointer[cluster.Snapshot]
	settings Settings
	nodes    map[string]*testNode
	quota    int64
	m        *Members
}

func (h *harness) set(fn func(*Settings)) {
	fn(&h.settings)
	h.members().SetSettings(h.settings)
}

func newHarness(t *testing.T, ids ...string) *harness {
	h := &harness{t: t, root: testpki.NewRoot(t), nodes: map[string]*testNode{}, settings: DefaultSettings()}
	h.settings.Diverse = false
	h.snap.Store(&cluster.Snapshot{Revoked: map[string]string{}})
	for _, id := range ids {
		h.add(id)
	}
	return h
}

func (h *harness) members() *Members {
	if h.m == nil {
		h.m = NewMembers(func() (cluster.Snapshot, bool) { return *h.snap.Load(), true }, nil, h.settings)
	}
	return h.m
}

func (h *harness) add(id string) *testNode {
	t := h.t
	f := h.root.Service(t, id, "backup")
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	n := &testNode{id: id, files: TLSFiles{Cert: f.Cert, Key: f.Key, Root: f.Root}, identity: identity, queue: Queue{Root: t.TempDir()}}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	n.lis, n.addr = lis, lis.Addr().String()
	h.nodes[id] = n
	s := *h.snap.Load()
	s.Members = append(append([]cluster.Member(nil), s.Members...), cluster.Member{NodeID: id, Status: cluster.StatusApproved, BackupAddr: n.addr})
	h.snap.Store(&s)
	h.start(n)
	return n
}

func (h *harness) start(n *testNode) {
	t := h.t
	if n.lis == nil {
		lis, err := net.Listen("tcp", n.addr)
		if err != nil {
			t.Fatal(err)
		}
		n.lis = lis
	}
	members := h.members()
	if n.storage == nil {
		n.storage = &FS{Root: n.queue.Peers(), Quota: h.quota}
		if err := n.queue.Init(); err != nil {
			t.Fatal(err)
		}
	}
	n.server = NewServer(ServerConfig{Self: n.id, Storage: n.storage, Roots: h.root.Pool(), View: members, TmpDir: n.queue.Peers(), Logger: quiet()})
	creds, err := ServerCredentials(n.files, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.grpc = grpc.NewServer(grpc.Creds(creds))
	backupv1.RegisterBackupServiceServer(n.grpc, n.server)
	go func(s *grpc.Server, l net.Listener) { _ = s.Serve(l) }(n.grpc, n.lis)
	signer, err := sigs.NewSigner(n.files.Cert, n.files.Key)
	if err != nil {
		t.Fatal(err)
	}
	dial := &GRPCDialer{TLS: n.files, Addr: members.Addr}
	t.Cleanup(dial.Close)
	n.agent, err = NewAgent(AgentConfig{
		Self: n.id, Queue: n.queue, Storage: n.storage, Members: members, Dial: dial, Server: n.server, Logger: quiet(),
		Protector: Protector{Recipient: n.identity.Recipient(), Signer: signer, Now: time.Now}, Tick: 50 * time.Millisecond, MaxBackoff: 200 * time.Millisecond,
		Roots: h.root.Pool(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.grpc.Stop)
}

func (h *harness) stop(n *testNode) {
	n.grpc.Stop()
	n.lis = nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func (h *harness) run(ctx context.Context, n *testNode) func() {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { n.agent.Run(ctx) })
	return func() { cancel(); wg.Wait() }
}

func seg(i int) string {
	return "00000001000000000000" + []string{"0000", "0001", "0002", "0003", "0004", "0005", "0006", "0007", "0008", "0009"}[i]
}

func (h *harness) archive(n *testNode, name string, body []byte) {
	h.t.Helper()
	src := filepath.Join(h.t.TempDir(), name)
	if err := os.WriteFile(src, body, 0o600); err != nil {
		h.t.Fatal(err)
	}
	if err := n.queue.Push(src, name); err != nil {
		h.t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out: %s", what)
}

func stored(n *testNode, owner string) []string {
	fs, _ := n.storage.List(owner)
	var out []string
	for _, f := range fs {
		out = append(out, f.Name)
	}
	slices.Sort(out)
	return out
}

func TestPushEncryptedSignedToRF(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c", "node-d")
	a := h.nodes["node-a"]
	stop := h.run(context.Background(), a)
	defer stop()
	plain := bytes.Repeat([]byte("patient amina belkacem;"), 2000)
	h.archive(a, seg(1), plain)
	place := h.members().Placement("node-a")
	if len(place.Replicas) != 2 {
		t.Fatalf("placement %+v, want rf=2", place)
	}
	for _, r := range place.Replicas {
		eventually(t, r+" holds the segment", func() bool { return slices.Contains(stored(h.nodes[r], "node-a"), seg(1)) })
		rd, sc, err := h.nodes[r].storage.Get("node-a", KindWAL, seg(1))
		if err != nil {
			t.Fatal(err)
		}
		cipher, _ := io.ReadAll(rd)
		rd.Close()
		if bytes.Contains(cipher, []byte("amina")) {
			t.Fatalf("%s stores plaintext", r)
		}
		if _, err := age.Decrypt(bytes.NewReader(cipher), h.nodes[r].identity); err == nil {
			t.Fatalf("%s decrypted node-a's backup with its own key", r)
		}
		out, err := age.Decrypt(bytes.NewReader(cipher), a.identity)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(out)
		if !bytes.Equal(got, plain) || sc.Owner != "node-a" {
			t.Fatal("decrypted content or sidecar owner differs")
		}
	}
	for _, other := range []string{"node-b", "node-c", "node-d"} {
		if !slices.Contains(place.Replicas, other) && len(stored(h.nodes[other], "node-a")) > 0 {
			t.Fatalf("%s is not a replica but holds node-a's backups", other)
		}
	}
	eventually(t, "segment safe", func() bool { return a.agent.Health().QueueSize == 0 })
}

func TestPlacementDeterministic(t *testing.T) {
	ms := []Candidate{{"node-a", "Algiers"}, {"node-b", "Oran"}, {"node-c", "Oran"}, {"node-d", "Annaba"}, {"node-e", "Algiers"}}
	want := Place("node-a", ms, 2, true)
	for i := 0; i < 20; i++ {
		shuffled := slices.Clone(ms)
		for j := range shuffled {
			k := (j*7 + i) % len(shuffled)
			shuffled[j], shuffled[k] = shuffled[k], shuffled[j]
		}
		if got := Place("node-a", shuffled, 2, true); !slices.Equal(got.Replicas, want.Replicas) {
			t.Fatalf("order %d: %v, want %v", i, got.Replicas, want.Replicas)
		}
	}
	if slices.Contains(want.Replicas, "node-a") {
		t.Fatal("owner is its own replica")
	}
	cities := map[string]bool{}
	for _, r := range want.Replicas {
		for _, m := range ms {
			if m.NodeID == r {
				if cities[m.City] {
					t.Fatalf("two replicas in %s: %v", m.City, want.Replicas)
				}
				cities[m.City] = true
			}
		}
	}
	if p := Place("node-a", ms[:2], 3, true); !p.UnderReplicated || len(p.Replicas) != 1 {
		t.Fatalf("rf above members-1: %+v", p)
	}
}

func TestReplicaDownThenResumesInOrder(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	a, b := h.nodes["node-a"], h.nodes["node-b"]
	h.stop(b)
	stop := h.run(context.Background(), a)
	defer stop()
	for i := 1; i <= 4; i++ {
		h.archive(a, seg(i), []byte{byte(i)})
	}
	eventually(t, "node-c has all four", func() bool { return len(stored(h.nodes["node-c"], "node-a")) == 4 })
	if hl := a.agent.Health(); hl.Replicas["node-b"].Lag != 4 {
		t.Fatalf("lag for the down replica = %+v", hl.Replicas["node-b"])
	}
	h.start(b)
	eventually(t, "node-b caught up", func() bool { return len(stored(b, "node-a")) == 4 })
	if got := stored(b, "node-a"); !slices.Equal(got, []string{seg(1), seg(2), seg(3), seg(4)}) {
		t.Fatalf("node-b holds %v", got)
	}
}

func TestGapIsRefilled(t *testing.T) {
	h := newHarness(t, "node-a", "node-b")
	h.set(func(s *Settings) { s.DefaultRF = 1 })
	a, b := h.nodes["node-a"], h.nodes["node-b"]
	stop := h.run(context.Background(), a)
	defer stop()
	h.archive(a, seg(1), []byte("1"))
	h.archive(a, seg(2), []byte("2"))
	eventually(t, "two segments on node-b", func() bool { return len(stored(b, "node-a")) == 2 })
	if err := b.storage.Delete("node-a", KindWAL, seg(2)); err != nil {
		t.Fatal(err)
	}
	h.archive(a, seg(3), []byte("3"))
	eventually(t, "node-b refilled the gap", func() bool {
		return slices.Equal(stored(b, "node-a"), []string{seg(1), seg(2), seg(3)})
	})
}

func TestTamperedFileFailsVerification(t *testing.T) {
	h := newHarness(t, "node-a", "node-b")
	h.set(func(s *Settings) { s.DefaultRF = 1 })
	a, b := h.nodes["node-a"], h.nodes["node-b"]
	stop := h.run(context.Background(), a)
	defer stop()
	h.archive(a, seg(1), []byte("payload"))
	eventually(t, "stored", func() bool { return len(stored(b, "node-a")) == 1 })
	path := filepath.Join(b.queue.Peers(), "node-a", "wal", seg(1)+CipherExt)
	raw, _ := os.ReadFile(path)
	raw[len(raw)-1] ^= 0xFF
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	client, err := (&GRPCDialer{TLS: a.files, Addr: h.members().Addr}).Client("node-b")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.ListBackups(context.Background(), &backupv1.ListBackupsRequest{Owner: "node-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetEntries()) != 1 || resp.GetEntries()[0].GetValid() {
		t.Fatalf("tampered file listed as valid: %+v", resp.GetEntries())
	}
}

func TestPushRejections(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	h.set(func(s *Settings) { s.DefaultRF = 1 })
	a := h.nodes["node-a"]
	replica := h.members().Placement("node-a").Replicas[0]
	var outsider string
	for _, id := range []string{"node-b", "node-c"} {
		if id != replica {
			outsider = id
		}
	}
	signer, _ := sigs.NewSigner(a.files.Cert, a.files.Key)
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	_ = os.WriteFile(src, []byte("x"), 0o600)
	p := Protector{Recipient: a.identity.Recipient(), Signer: signer, Now: time.Now}
	if _, err := p.Protect(src, dir, seg(1)); err != nil {
		t.Fatal(err)
	}
	push := func(asFiles TLSFiles, to string) error {
		cfg, err := mtls.ClientConfig(asFiles.Cert, asFiles.Key, asFiles.Root, "backup."+to+".saga")
		if err != nil {
			t.Fatal(err)
		}
		conn, err := grpc.NewClient(h.nodes[to].addr, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		sc, _ := os.ReadFile(filepath.Join(dir, seg(1)+SidecarExt))
		f, _ := os.Open(filepath.Join(dir, seg(1)+CipherExt))
		defer f.Close()
		return pushReader(context.Background(), backupv1.NewBackupServiceClient(conn), "node-a", KindWAL, seg(1), f, sc)
	}
	grpcID := h.root.Service(t, "node-a", "grpc")
	if err := push(TLSFiles{Cert: grpcID.Cert, Key: grpcID.Key, Root: grpcID.Root}, replica); err == nil {
		t.Fatal("a grpc identity pushed a backup")
	}
	if err := push(h.nodes[outsider].files, replica); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("push of node-a's file by %s while node-a is online: %v", outsider, err)
	}
	if err := push(a.files, outsider); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("push to non-replica %s: %v", outsider, err)
	}
	if err := push(a.files, replica); err != nil {
		t.Fatalf("legitimate push: %v", err)
	}
}

func TestReplacementReplicaThenOldReleased(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	a := h.nodes["node-a"]
	stop := h.run(context.Background(), a)
	defer stop()
	h.archive(a, seg(1), []byte("1"))
	base := BaseName(time.Now(), seg(2))
	h.archive(a, base, []byte("base"))
	h.archive(a, seg(2), []byte("2"))
	h.archive(a, seg(3), []byte("3"))
	before := h.members().Placement("node-a").Replicas
	for _, r := range before {
		eventually(t, r+" has 4 files", func() bool { return len(stored(h.nodes[r], "node-a")) == 4 })
	}
	var newcomer string
	for i := 0; i < 50 && newcomer == ""; i++ {
		id := "node-n" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		cand := append(h.members().Candidates(), Candidate{NodeID: id})
		if slices.Contains(Place("node-a", cand, 2, false).Replicas, id) {
			newcomer = id
		}
	}
	if newcomer == "" {
		t.Fatal("no node id takes over a placement")
	}
	n := h.add(newcomer)
	after := h.members().Placement("node-a").Replicas
	var released string
	for _, r := range before {
		if !slices.Contains(after, r) {
			released = r
		}
	}
	fromBase := []string{seg(2), seg(3), base}
	slices.Sort(fromBase)
	eventually(t, newcomer+" receives the latest base and later wal", func() bool { return slices.Equal(stored(n, "node-a"), fromBase) })
	eventually(t, released+" released what its successor confirmed", func() bool {
		return slices.Equal(stored(h.nodes[released], "node-a"), []string{seg(1)})
	})
	for _, r := range after {
		if r != newcomer && len(stored(h.nodes[r], "node-a")) != 4 {
			t.Fatalf("%s holds %v after the handover", r, stored(h.nodes[r], "node-a"))
		}
	}
}

func TestQuotaRejected(t *testing.T) {
	h := &harness{t: t, root: testpki.NewRoot(t), nodes: map[string]*testNode{}, settings: DefaultSettings(), quota: 600}
	h.settings.DefaultRF, h.settings.Diverse = 1, false
	h.snap.Store(&cluster.Snapshot{Revoked: map[string]string{}})
	h.add("node-a")
	b := h.add("node-b")
	a := h.nodes["node-a"]
	stop := h.run(context.Background(), a)
	defer stop()
	h.archive(a, seg(1), bytes.Repeat([]byte{1}, 100))
	eventually(t, "first segment stored", func() bool { return len(stored(b, "node-a")) == 1 })
	h.archive(a, seg(2), bytes.Repeat([]byte{2}, 900))
	eventually(t, "quota reported", func() bool {
		_, rejected := b.server.Rejections()["node-a"]
		return rejected && a.agent.Health().Replicas["node-b"].LastError != ""
	})
	if len(stored(b, "node-a")) != 1 {
		t.Fatal("over-quota file stored")
	}
}

func TestRetention(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	h.set(func(s *Settings) { s.KeepBase = 1 })
	a := h.nodes["node-a"]
	stop := h.run(context.Background(), a)
	defer stop()
	old := BaseName(time.Now().Add(-time.Hour), seg(1))
	h.archive(a, old, []byte("old base"))
	h.archive(a, seg(1), []byte("1"))
	h.archive(a, seg(2), []byte("2"))
	for _, r := range h.members().Placement("node-a").Replicas {
		eventually(t, r+" has 3", func() bool { return len(stored(h.nodes[r], "node-a")) == 3 })
	}
	newer := BaseName(time.Now(), seg(3))
	h.archive(a, newer, []byte("new base"))
	h.archive(a, seg(3), []byte("3"))
	want := []string{seg(3), newer}
	slices.Sort(want)
	for _, r := range h.members().Placement("node-a").Replicas {
		eventually(t, r+" keeps only the newest base and later wal", func() bool { return slices.Equal(stored(h.nodes[r], "node-a"), want) })
	}
	eventually(t, "owner queue trimmed", func() bool {
		files, _ := a.queue.Ready()
		var names []string
		for _, f := range files {
			names = append(names, f.Name)
		}
		slices.Sort(names)
		return slices.Equal(names, want)
	})
}

func TestArchiveNeverBlocksOnNetwork(t *testing.T) {
	h := newHarness(t, "node-a", "node-b", "node-c")
	a := h.nodes["node-a"]
	for _, id := range []string{"node-b", "node-c"} {
		h.stop(h.nodes[id])
	}
	stop := h.run(context.Background(), a)
	defer stop()
	for i := 1; i <= 9; i++ {
		start := time.Now()
		h.archive(a, seg(i), bytes.Repeat([]byte{byte(i)}, 16<<10))
		if d := time.Since(start); d > time.Second {
			t.Fatalf("push %d took %s with replicas down", i, d)
		}
	}
	eventually(t, "segments encrypted and waiting", func() bool {
		files, _ := a.queue.Ready()
		return len(files) == 9 && a.agent.Health().QueueSize == 9
	})
}

func TestKindOf(t *testing.T) {
	for name, want := range map[string]Kind{
		"000000010000000000000004":                       KindWAL,
		"000000010000000000000004.00000028.backup":       KindWAL,
		"00000002.history":                               KindWAL,
		"000000010000000000000004.partial":               KindWAL,
		"base-20261211T202721Z-000000010000000000000003": KindBase,
	} {
		if got, err := KindOf(name); err != nil || got != want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	for _, bad := range []string{"../etc/passwd", "00000001000000000000000g", "x.history", "base-x"} {
		if _, err := KindOf(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if _, ok := PrevSegment("00000002.history"); ok {
		t.Error("a history file has no previous segment")
	}
}
