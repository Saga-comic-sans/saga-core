package server_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/internal/pd/raftnode"
	"github.com/hikiuzrx/saga/internal/pd/server"
	"github.com/hikiuzrx/saga/internal/pd/transport"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

type pd struct {
	t          *testing.T
	id         string
	addr       string
	dataDir    string
	tls        transport.TLSFiles
	seeds      []config.Seed
	boot       bool
	backupAddr string
	srv        *server.Server
	cancel     context.CancelFunc
}

type cluster struct {
	t     *testing.T
	root  *testCA
	nodes map[string]*pd
	admin *tls.Config
}

func newCluster(t *testing.T) *cluster {
	return &cluster{t: t, root: newRoot(t), nodes: map[string]*pd{}}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func (c *cluster) add(id string, boot bool, seeds ...string) *pd {
	p := &pd{t: c.t, id: id, addr: freeAddr(c.t), dataDir: c.t.TempDir(), tls: c.root.pdCert(c.t, id), boot: boot}
	for _, s := range seeds {
		p.seeds = append(p.seeds, config.Seed{NodeID: s, Addr: c.nodes[s].addr})
	}
	c.nodes[id] = p
	return p
}

func (p *pd) config() server.Config {
	return server.Config{
		NodeID: p.id, DataDir: p.dataDir, Addr: p.addr, AdvertiseAddr: p.addr, Bootstrap: p.boot, Seeds: p.seeds,
		JoinTimeout: 3 * time.Second, Tick: 10 * time.Millisecond, HeartbeatTick: 1, ElectionTick: 10, SnapshotCount: 50,
		LeaseInterval: 100 * time.Millisecond, LeaseTTL: 400 * time.Millisecond, TLS: p.tls, BackupAddr: p.backupAddr,
		Profile: fsm.Profile{Name: "Hospital " + p.id, City: "Algiers", Lat: 36.75, Lng: 3.06},
		Logger:  testLogger(p.id),
	}
}

func (p *pd) start() error {
	p.t.Helper()
	srv, err := server.New(p.config())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := srv.Start(ctx); err != nil {
		cancel()
		return err
	}
	p.srv, p.cancel = srv, cancel
	p.t.Cleanup(p.stop)
	return nil
}

func (p *pd) mustStart() *pd {
	p.t.Helper()
	if err := p.start(); err != nil {
		p.t.Fatalf("%s start: %v", p.id, err)
	}
	return p
}

func (p *pd) stop() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	select {
	case <-p.srv.Done():
	case <-time.After(10 * time.Second):
		p.t.Errorf("%s did not stop", p.id)
	}
	p.cancel = nil
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (p *pd) member(id string) (fsm.Member, bool) { return p.srv.FSM().Member(id) }

func (p *pd) isLeader() bool { n := p.srv.Node(); return n != nil && n.Status().Role == "leader" }

func (c *cluster) leader() *pd {
	for _, p := range c.nodes {
		if p.cancel != nil && p.isLeader() {
			return p
		}
	}
	return nil
}

func (c *cluster) waitLeader() *pd {
	var l *pd
	eventually(c.t, "a leader", func() bool { l = c.leader(); return l != nil })
	return l
}

func (c *cluster) voters(p *pd) []string {
	v, _ := p.srv.Node().ConfState()
	var out []string
	for _, id := range v {
		for _, q := range c.nodes {
			if q.srv != nil && q.srv.Node() != nil && q.srv.Node().ID() == id {
				out = append(out, q.id)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (c *cluster) learners(p *pd) []string {
	_, l := p.srv.Node().ConfState()
	var out []string
	for _, id := range l {
		for _, q := range c.nodes {
			if q.srv != nil && q.srv.Node() != nil && q.srv.Node().ID() == id {
				out = append(out, q.id)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (c *cluster) adminPost(p *pd, path, body string) (int, string) {
	c.t.Helper()
	if c.admin == nil {
		c.admin = c.root.adminTLS(c.t, "alice", "")
	}
	cfg := c.admin.Clone()
	cfg.ServerName = transport.ServerName(p.id)
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 20 * time.Second}
	resp, err := hc.Post("https://"+p.srv.AdminAddr()+path, "application/json", bytes.NewBufferString(body))
	if err != nil {
		c.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (c *cluster) threeVoters() (a, b, cc *pd) {
	c.t.Helper()
	a = c.add("node-a", true).mustStart()
	c.waitLeader()
	b = c.add("node-b", false, "node-a").mustStart()
	cc = c.add("node-c", false, "node-a").mustStart()
	if code, body := c.adminPost(a, "/members/node-b/promote?with=node-c", ""); code != http.StatusOK {
		c.t.Fatalf("promote: %d %s", code, body)
	}
	eventually(c.t, "3 voters", func() bool { return len(c.voters(a)) == 3 })
	return a, b, cc
}

func TestBootstrapAndJoinViaSeeds(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	down := c.add("node-z", false)
	b := c.add("node-b", false)
	b.seeds = []config.Seed{{NodeID: "node-z", Addr: down.addr}, {NodeID: "node-a", Addr: a.addr}}
	b.mustStart()

	eventually(t, "node-b known to node-b and node-a", func() bool {
		ma, okA := a.member("node-b")
		mb, okB := b.member("node-a")
		return okA && okB && ma.Status == fsm.StatusApproved && mb.Voter
	})
	m, _ := a.member("node-b")
	if m.Voter || m.Profile.City != "Algiers" || m.CAFingerprint == "" || m.Addr != b.addr {
		t.Fatalf("node-b record = %+v, want a learner with its profile, fingerprint and address", m)
	}
	if got := c.learners(a); !slices.Equal(got, []string{"node-b"}) {
		t.Fatalf("learners = %v", got)
	}
}

func TestJoinViaFollowerIsForwarded(t *testing.T) {
	c := newCluster(t)
	a, b, _ := c.threeVoters()
	follower := b
	if b.isLeader() {
		follower = a
	}
	d := c.add("node-d", false, follower.id).mustStart()
	eventually(t, "node-d learner", func() bool { return slices.Contains(c.learners(c.waitLeader()), d.id) })
}

func TestJoinRefusals(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()

	t.Run("certificate from another root", func(t *testing.T) {
		p := c.add("node-x", false, "node-a")
		other := newRoot(t)
		p.tls = other.pdCert(t, "node-x")
		if err := p.start(); err == nil {
			t.Fatal("join with a foreign root succeeded")
		}
		if _, ok := a.member("node-x"); ok {
			t.Fatal("node-x became a member")
		}
	})

	t.Run("certificate claiming another node", func(t *testing.T) {
		p := c.add("node-y", false, "node-a")
		p.tls = c.root.pdCert(t, "node-w")
		err := p.start()
		if err == nil || !strings.Contains(err.Error(), "claims node-y") {
			t.Fatalf("err = %v, want a refusal naming the claimed node", err)
		}
	})

	t.Run("revoked node", func(t *testing.T) {
		p := c.add("node-r", false, "node-a").mustStart()
		eventually(t, "node-r member", func() bool { _, ok := a.member("node-r"); return ok })
		if code, body := c.adminPost(a, "/members/node-r/revoke", ""); code != http.StatusOK {
			t.Fatalf("revoke: %d %s", code, body)
		}
		m, _ := a.member("node-r")
		if who, ok := a.srv.FSM().Revoked(m.CAFingerprint); !ok || who != "node-r" || m.Status != fsm.StatusRevoked {
			t.Fatalf("after revoke: %+v revoked=%v", m, ok)
		}
		p.stop()
		_ = os.RemoveAll(p.dataDir)
		if err := p.start(); err == nil {
			t.Fatal("revoked node joined again")
		}
	})
}

func TestPromoteVoterCounts(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	for _, id := range []string{"node-b", "node-c", "node-d"} {
		c.add(id, false, "node-a").mustStart()
	}
	eventually(t, "3 learners", func() bool { return len(c.learners(a)) == 3 })

	if code, _ := c.adminPost(a, "/members/node-b/promote", ""); code != http.StatusConflict {
		t.Fatalf("promote to 2 voters: status %d, want 409", code)
	}
	if code, body := c.adminPost(a, "/members/node-b/promote?with=node-c", ""); code != http.StatusOK {
		t.Fatalf("promote to 3 voters: %d %s", code, body)
	}
	eventually(t, "3 voters", func() bool { return len(c.voters(a)) == 3 })
	if code, _ := c.adminPost(a, "/members/node-d/promote", ""); code != http.StatusConflict {
		t.Fatalf("promote to 4 voters: status %d, want 409", code)
	}
	if code, _ := c.adminPost(a, "/members/node-c/demote", ""); code != http.StatusConflict {
		t.Fatalf("demote to 2 voters: status %d, want 409", code)
	}
}

func TestAdminEndpointsNeedAdminCert(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	kp, err := tls.LoadX509KeyPair(a.tls.Cert, a.tls.Key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := c.root.adminTLS(t, "alice", "node-a")
	cfg.Certificates = []tls.Certificate{kp}
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 5 * time.Second}
	resp, err := hc.Post("https://"+a.srv.AdminAddr()+"/members/node-a/revoke", "application/json", nil)
	if err == nil {
		resp.Body.Close()
		t.Fatalf("node certificate reached an admin endpoint: %d", resp.StatusCode)
	}
}

func TestLeaseDownAndBack(t *testing.T) {
	c := newCluster(t)
	a, _, cc := c.threeVoters()
	cc.stop()
	eventually(t, "node-c down", func() bool {
		m, _ := a.member("node-c")
		return time.Now().UnixMilli() > m.LeaseExpiresUnixMs && m.Status == fsm.StatusApproved
	})
	before, _ := a.srv.FSM().Members()
	cc.seeds = nil
	cc.mustStart()
	eventually(t, "node-c alive", func() bool {
		m, _ := a.member("node-c")
		return time.Now().UnixMilli() < m.LeaseExpiresUnixMs
	})
	after, _ := a.srv.FSM().Members()
	if len(before) != len(after) || len(c.voters(a)) != 3 {
		t.Fatalf("members %d -> %d, voters %v: restart must not join again", len(before), len(after), c.voters(a))
	}
}

func TestRestartIgnoresSeeds(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	b := c.add("node-b", false, "node-a").mustStart()
	eventually(t, "node-b member", func() bool { _, ok := a.member("node-b"); return ok })
	b.stop()
	b.seeds = []config.Seed{{NodeID: "node-q", Addr: freeAddr(t)}}
	b.mustStart()
	if !b.srv.Node().Restarted() {
		t.Fatal("node-b did not restart from its raft state")
	}
	eventually(t, "node-b caught up", func() bool { return b.srv.Node().Applied() >= a.srv.Node().Applied() })
}

func TestDecommissionVoter(t *testing.T) {
	c := newCluster(t)
	a, _, cc := c.threeVoters()
	c.add("node-d", false, "node-a").mustStart()
	eventually(t, "node-d live learner", func() bool {
		m, _ := a.member("node-d")
		return slices.Contains(c.learners(a), "node-d") && time.Now().UnixMilli() < m.LeaseExpiresUnixMs
	})
	fp := func() string { m, _ := a.member("node-c"); return m.CAFingerprint }()

	l := c.waitLeader()
	if l == cc {
		l = a
	}
	if code, body := c.adminPost(l, "/members/node-c/decommission", `{"new_owner":"node-a"}`); code != http.StatusOK {
		t.Fatalf("decommission: %d %s", code, body)
	}
	eventually(t, "node-d promoted, node-c gone", func() bool {
		v := c.voters(a)
		return len(v) == 3 && slices.Contains(v, "node-d") && !slices.Contains(v, "node-c")
	})
	m, _ := a.member("node-c")
	if m.Status != fsm.StatusRemoved {
		t.Fatalf("node-c status = %s, want removed", m.Status)
	}
	if who, ok := a.srv.FSM().Revoked(fp); !ok || who != "node-c" {
		t.Fatal("node-c intermediate is not revoked")
	}
	if tr := a.srv.FSM().Transfers(); len(tr) != 1 || tr[0].From != "node-c" || tr[0].To != "node-a" {
		t.Fatalf("transfers = %+v", tr)
	}
}

func TestBootstrapRefusedWithSeeds(t *testing.T) {
	c := newCluster(t)
	c.add("node-a", true).mustStart()
	p := c.add("node-b", true, "node-a")
	if err := p.start(); !errors.Is(err, server.ErrBootstrapWithSeeds) {
		t.Fatalf("err = %v, want ErrBootstrapWithSeeds", err)
	}
	if _, err := os.Stat(filepath.Join(p.dataDir, "wal")); err == nil {
		t.Fatal("refused bootstrap still wrote raft state")
	}
}

func TestTwoBootstrapsSplitBrain(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	b := c.add("node-b", true).mustStart()
	eventually(t, "two leaders", func() bool { return a.isLeader() && b.isLeader() })
	if _, ok := a.member("node-b"); ok {
		t.Fatal("independent bootstraps must not see each other")
	}
}

func TestUpdateProfileOwnNodeOnly(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	b := c.add("node-b", false, "node-a").mustStart()
	eventually(t, "node-b member", func() bool { _, ok := a.member("node-b"); return ok })

	cfg, err := mtls.ClientConfig(b.tls.Cert, b.tls.Key, b.tls.Root, transport.ServerName("node-a"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient(a.addr, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pdv1.NewPDServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = client.UpdateProfile(ctx, &pdv1.UpdateProfileRequest{NodeId: "node-a", Profile: &pdv1.Profile{Name: "x"}})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("update another node's profile: %v, want PermissionDenied", err)
	}
	if _, err := client.UpdateProfile(ctx, &pdv1.UpdateProfileRequest{NodeId: "node-b", Profile: &pdv1.Profile{Name: "Oran General", City: "Oran"}}); err != nil {
		t.Fatalf("update own profile: %v", err)
	}
	eventually(t, "profile replicated", func() bool { m, _ := a.member("node-b"); return m.Profile.City == "Oran" })
}

func testLogger(id string) *slog.Logger {
	if os.Getenv("PD_TEST_LOG") == "" {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})).With("pd", id)
}

func TestWatchOwnBackendOnly(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	watch := func(asNode, svc string) (pdv1.PDService_WatchClient, context.CancelFunc) {
		inter := c.root.intermediate(t, asNode)
		crt, key := inter.leaf(t, "spiffe://saga/"+asNode+"/"+svc, []string{svc + "." + asNode + ".saga"}, inter.cert)
		cfg, err := mtls.ClientConfig(crt, key, c.root.rootFile(), transport.ServerName("node-a"))
		if err != nil {
			t.Fatal(err)
		}
		conn, err := grpc.NewClient(a.addr, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		stream, err := pdv1.NewPDServiceClient(conn).Watch(ctx, &pdv1.WatchRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return stream, cancel
	}

	other, cancel := watch("node-b", "grpc")
	defer cancel()
	if _, err := other.Recv(); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("watch from node-b's backend: %v, want PermissionDenied", err)
	}

	own, cancel := watch("node-a", "grpc")
	defer cancel()
	first, err := own.Recv()
	if err != nil || len(first.GetMembers()) != 1 {
		t.Fatalf("first snapshot: %v %v", first, err)
	}
	c.add("node-b", false, "node-a").mustStart()
	if code, body := c.adminPost(a, "/members/node-b/revoke", ""); code != http.StatusOK {
		t.Fatalf("revoke: %d %s", code, body)
	}
	for {
		snap, err := own.Recv()
		if err != nil {
			t.Fatalf("watch: %v", err)
		}
		if len(snap.GetRevoked()) == 1 && snap.GetRevoked()[0].GetNodeId() == "node-b" && snap.GetAppliedIndex() > first.GetAppliedIndex() {
			return
		}
	}
}

func TestBackupIdentityAndSettings(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	client := func(node, svc string) pdv1.PDServiceClient {
		inter := c.root.intermediate(t, node)
		crt, key := inter.leaf(t, "spiffe://saga/"+node+"/"+svc, []string{svc + "." + node + ".saga"}, inter.cert)
		cfg, err := mtls.ClientConfig(crt, key, c.root.rootFile(), transport.ServerName("node-a"))
		if err != nil {
			t.Fatal(err)
		}
		conn, err := grpc.NewClient(a.addr, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return pdv1.NewPDServiceClient(conn)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := client("node-a", "backup").Watch(ctx, &pdv1.WatchRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("backup identity of node-a watching its pd: %v", err)
	}
	report := &pdv1.ReportBackupRequest{Owner: "node-a", Replicas: []string{"node-b"}, LatestBase: "base-x", SafeWal: map[string]string{"node-b": "000000010000000000000003"}}
	if _, err := client("node-a", "grpc").ReportBackup(ctx, report); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("report from a grpc identity: %v", err)
	}
	if _, err := client("node-b", "backup").ReportBackup(ctx, report); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("report for node-a from node-b: %v", err)
	}
	if _, err := client("node-a", "backup").ReportBackup(ctx, report); err != nil {
		t.Fatalf("report: %v", err)
	}
	if got := a.srv.FSM().Backups()["node-a"]; got.LatestBase != "base-x" || got.SafeWAL["node-b"] != "000000010000000000000003" {
		t.Fatalf("recorded %+v", got)
	}

	put := func(key, body string) int {
		cfg := c.root.adminTLS(t, "alice", "node-a")
		hc := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 10 * time.Second}
		req, _ := http.NewRequest(http.MethodPut, "https://"+a.srv.AdminAddr()+"/config/"+key, strings.NewReader(body))
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := put("backup.default_rf", `{"value":"3"}`); code != http.StatusOK {
		t.Fatalf("set backup.default_rf: %d", code)
	}
	if v, ok, _ := a.srv.FSM().Config("backup.default_rf"); !ok || v != "3" {
		t.Fatalf("backup.default_rf = %q", v)
	}
	for key, body := range map[string]string{"backup.default_rf": `{"value":"0"}`, "raft.tick": `{"value":"1"}`, "backup.down_grace": `{"value":"soon"}`} {
		if code := put(key, body); code != http.StatusBadRequest {
			t.Fatalf("%s %s: %d, want 400", key, body, code)
		}
	}
}

func TestRestartUpdatesOwnAddresses(t *testing.T) {
	c := newCluster(t)
	a := c.add("node-a", true).mustStart()
	c.waitLeader()
	b := c.add("node-b", false, "node-a").mustStart()
	eventually(t, "node-b member", func() bool { _, ok := a.member("node-b"); return ok })
	b.stop()
	b.backupAddr = "backup.node-b.saga:9443"
	b.mustStart()
	eventually(t, "node-b backup address recorded", func() bool {
		m, _ := a.member("node-b")
		return m.BackupAddr == "backup.node-b.saga:9443"
	})
}

func TestReadmitWithNewIntermediate(t *testing.T) {
	c := newCluster(t)
	a, b, _ := c.threeVoters()
	old, _ := a.member("node-b")
	if code, body := c.adminPost(a, "/members/node-b/revoke-intermediate", ""); code != http.StatusOK {
		t.Fatalf("revoke-intermediate: %d %s", code, body)
	}
	if who, ok := a.srv.FSM().Revoked(old.CAFingerprint); !ok || who != "node-b" {
		t.Fatal("old intermediate not revoked")
	}
	if m, _ := a.member("node-b"); m.Status != fsm.StatusApproved {
		t.Fatalf("member status %s, want approved (only the intermediate is revoked)", m.Status)
	}
	b.stop()
	_ = os.RemoveAll(b.dataDir)
	b.dataDir = t.TempDir()
	b.tls = c.root.pdCert(t, "node-b")
	b.seeds = []config.Seed{{NodeID: "node-a", Addr: a.addr}}
	b.mustStart()
	eventually(t, "node-b re-admitted with its new intermediate", func() bool {
		m, _ := a.member("node-b")
		return m.CAFingerprint != old.CAFingerprint && m.Status == fsm.StatusApproved && slices.Contains(c.learners(a), "node-b")
	})
	if code, body := c.adminPost(a, "/members/node-b/promote", ""); code != http.StatusOK {
		t.Fatalf("promote back: %d %s", code, body)
	}
	eventually(t, "3 voters again", func() bool { return len(c.voters(a)) == 3 })
	eventually(t, "node-b caught up", func() bool { return b.srv.Node().Applied() >= a.srv.Node().Applied()-1 })
	time.Sleep(time.Second)
	eventually(t, "re-admitted node-b keeps renewing its lease", func() bool {
		m, _ := a.member("node-b")
		return m.LeaseExpiresUnixMs > time.Now().Add(200*time.Millisecond).UnixMilli()
	})
}

func TestQuorumLossRecovery(t *testing.T) {
	c := newCluster(t)
	a, b, cc := c.threeVoters()
	r := c.add("node-r", false, "node-a").mustStart()
	eventually(t, "node-r member", func() bool { _, ok := a.member("node-r"); return ok })
	if code, body := c.adminPost(a, "/members/node-r/revoke", ""); code != http.StatusOK {
		t.Fatalf("revoke: %d %s", code, body)
	}
	revokedFP := func() string { m, _ := a.member("node-r"); return m.CAFingerprint }()
	r.stop()
	before, _ := a.srv.FSM().Members()

	for _, p := range []*pd{a, b, cc} {
		p.stop()
	}
	for _, p := range []*pd{b, cc} {
		_ = os.RemoveAll(p.dataDir)
		p.dataDir = t.TempDir()
	}
	cfg := a.config()
	rep, err := raftnode.ForceSoleVoter(context.Background(), raftnode.Config{
		NodeID: a.id, DataDir: a.dataDir, TickInterval: cfg.Tick, HeartbeatTick: cfg.HeartbeatTick, ElectionTick: cfg.ElectionTick, Logger: cfg.Logger,
	})
	if err != nil || rep.OldVoters != 3 {
		t.Fatalf("recover: %+v %v", rep, err)
	}
	a.boot = false
	a.mustStart()
	eventually(t, "node-a leads alone", func() bool { return a.isLeader() && slices.Equal(c.voters(a), []string{"node-a"}) })
	after, _ := a.srv.FSM().Members()
	if len(after) != len(before) {
		t.Fatalf("members %d -> %d", len(before), len(after))
	}
	if who, ok := a.srv.FSM().Revoked(revokedFP); !ok || who != "node-r" {
		t.Fatal("revocation list lost")
	}
	for _, p := range []*pd{b, cc} {
		p.seeds = []config.Seed{{NodeID: "node-a", Addr: a.addr}}
		p.mustStart()
	}
	eventually(t, "node-b and node-c rejoin as learners", func() bool { return len(c.learners(a)) >= 2 })
	if code, body := c.adminPost(a, "/members/node-b/promote?with=node-c", ""); code != http.StatusOK {
		t.Fatalf("promote: %d %s", code, body)
	}
	eventually(t, "3 voters again", func() bool { return len(c.voters(a)) == 3 })
	set := func() error {
		n := a.srv.Node()
		cmd, _ := fsm.NewSetConfig("after-recovery", "1")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := n.Propose(ctx, cmd)
		return err
	}
	var err2 error
	for i := 0; i < 5; i++ {
		if err2 = set(); err2 == nil {
			break
		}
	}
	if err2 != nil {
		for _, p := range []*pd{a, b, cc} {
			st := p.srv.Node().Status()
			t.Logf("%s role=%s leader=%x applied=%d commit=%d", p.id, st.Role, st.Leader, st.Applied, st.Commit)
		}
		t.Fatalf("write after recovery: %v", err2)
	}
}
