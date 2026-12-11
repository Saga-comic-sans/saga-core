package raftnode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"sync"
	"testing"
	"time"

	"go.etcd.io/raft/v3/raftpb"

	"github.com/hikiuzrx/saga/internal/pd/fsm"
)

// memNet delivers raft messages between nodes in one process; links can be cut.
type memNet struct {
	mu      sync.Mutex
	nodes   map[uint64]*Node
	inboxes map[uint64]chan *raftpb.Message
	cut     map[[2]uint64]bool
}

func newMemNet() *memNet {
	return &memNet{nodes: map[uint64]*Node{}, inboxes: map[uint64]chan *raftpb.Message{}, cut: map[[2]uint64]bool{}}
}

func (m *memNet) attach(ctx context.Context, n *Node) {
	inbox := make(chan *raftpb.Message, 4096)
	m.mu.Lock()
	m.nodes[n.ID()] = n
	m.inboxes[n.ID()] = inbox
	m.mu.Unlock()
	n.SetTransport(sender{net: m, from: n.ID()})
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-n.Done():
				return
			case msg := <-inbox:
				_ = n.Step(ctx, msg)
				if msg.GetType() == raftpb.MessageType_MsgSnap {
					m.mu.Lock()
					src := m.nodes[msg.GetFrom()]
					m.mu.Unlock()
					if src != nil {
						src.ReportSnapshot(n.ID(), true)
					}
				}
			}
		}
	}()
}

func (m *memNet) detach(id uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.nodes, id)
	delete(m.inboxes, id)
}

func (m *memNet) setCut(a, b uint64, cut bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cut[[2]uint64{a, b}] = cut
	m.cut[[2]uint64{b, a}] = cut
}

type sender struct {
	net  *memNet
	from uint64
}

func (s sender) Send(msgs []*raftpb.Message) {
	for _, msg := range msgs {
		s.net.mu.Lock()
		inbox, ok := s.net.inboxes[msg.GetTo()]
		cut := s.net.cut[[2]uint64{s.from, msg.GetTo()}]
		src := s.net.nodes[s.from]
		s.net.mu.Unlock()
		if !ok || cut {
			if src != nil {
				src.ReportUnreachable(msg.GetTo())
				if msg.GetType() == raftpb.MessageType_MsgSnap {
					src.ReportSnapshot(msg.GetTo(), false)
				}
			}
			continue
		}
		select {
		case inbox <- msg:
		default:
		}
	}
}

type member struct {
	nodeID string
	dir    string
	node   *Node
	fsm    *fsm.FSM
	cancel context.CancelFunc
	runErr chan error
}

type cluster struct {
	t       *testing.T
	net     *memNet
	members []*member
	cfg     func(nodeID, dir string) Config
}

func newCluster(t *testing.T, snapshotCount uint64) *cluster {
	t.Helper()
	ids := []string{"node-a", "node-b", "node-c"}
	peers := make([]Peer, len(ids))
	for i, id := range ids {
		peers[i] = Peer{NodeID: id, Addr: "pd." + id + ".saga:7000"}
	}
	c := &cluster{t: t, net: newMemNet()}
	c.cfg = func(nodeID, dir string) Config {
		return Config{
			NodeID: nodeID, Peers: peers, DataDir: dir,
			TickInterval: 10 * time.Millisecond, HeartbeatTick: 2, ElectionTick: 20,
			SnapshotCount: snapshotCount, CatchUpEntries: 5, KeepSnapshots: 2,
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		}
	}
	for _, id := range ids {
		m := &member{nodeID: id, dir: t.TempDir()}
		c.members = append(c.members, m)
		c.start(m)
	}
	t.Cleanup(func() {
		for _, m := range c.members {
			c.stop(m)
		}
	})
	return c
}

func (c *cluster) start(m *member) {
	c.t.Helper()
	m.fsm = fsm.New()
	n, err := New(c.cfg(m.nodeID, m.dir), m.fsm)
	if err != nil {
		c.t.Fatalf("start %s: %v", m.nodeID, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.node, m.cancel, m.runErr = n, cancel, make(chan error, 1)
	c.net.attach(ctx, n)
	errc := m.runErr
	go func() { errc <- n.Run(ctx) }()
}

func (c *cluster) stop(m *member) {
	if m.cancel == nil {
		return
	}
	m.cancel()
	<-m.node.Done()
	c.net.detach(m.node.ID())
	m.cancel = nil
}

func (c *cluster) leader(within time.Duration, among ...*member) *member {
	c.t.Helper()
	if len(among) == 0 {
		among = c.members
	}
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		for _, m := range among {
			if m.cancel != nil && m.node.Status().Role == "leader" {
				return m
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatalf("no leader within %s", within)
	return nil
}

func (c *cluster) others(not *member) []*member {
	var out []*member
	for _, m := range c.members {
		if m != not {
			out = append(out, m)
		}
	}
	return out
}

func set(t *testing.T, m *member, key, value string) fsm.Result {
	t.Helper()
	cmd, err := fsm.NewSetConfig(key, value)
	if err != nil {
		t.Fatal(err)
	}
	// Like a real client, retry a proposal lost to a leader change.
	deadline := time.Now().Add(5 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		res, err := m.node.Propose(ctx, cmd)
		cancel()
		if err == nil {
			return res
		}
		if time.Now().After(deadline) {
			t.Fatalf("set %s on %s: %v", key, m.nodeID, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func trySet(m *member, key, value string, timeout time.Duration) error {
	cmd, _ := fsm.NewSetConfig(key, value)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	_, err := m.node.Propose(ctx, cmd)
	return err
}

func eventually(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("not within %s: %s", within, what)
}

func value(m *member, key string) string {
	v, _, _ := m.fsm.Config(key)
	return v
}

func snapshots(t *testing.T, ms ...*member) []string {
	t.Helper()
	out := make([]string, len(ms))
	for i, m := range ms {
		b, err := m.fsm.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		out[i] = string(b)
	}
	return out
}

func identical(t *testing.T, ms ...*member) bool {
	t.Helper()
	s := snapshots(t, ms...)
	for _, x := range s[1:] {
		if x != s[0] {
			return false
		}
	}
	return true
}

// 1. Leader elected; writes on the leader and on a follower apply on all three.
func TestElectionAndWrites(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 10000)
	l := c.leader(3 * time.Second)
	f := c.others(l)[0]
	set(t, l, "rf", "2")
	set(t, f, "forwarded", "yes")
	eventually(t, 3*time.Second, "both writes on every node", func() bool {
		for _, m := range c.members {
			if value(m, "rf") != "2" || value(m, "forwarded") != "yes" {
				return false
			}
		}
		return true
	})
	members, _ := l.fsm.Members()
	if len(members) != 3 || members[0].NodeID != "node-a" || members[2].Addr != "pd.node-c.saga:7000" {
		t.Fatalf("members = %+v", members)
	}
}

// 2. Kill the leader: a new one is elected and writes continue.
func TestLeaderFailover(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 10000)
	old := c.leader(3 * time.Second)
	set(t, old, "before", "1")
	c.stop(old)
	start := time.Now()
	nl := c.leader(3*time.Second, c.others(old)...)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("failover took %s", time.Since(start))
	}
	set(t, nl, "after", "1")
	for _, m := range c.others(old) {
		if value(m, "after") != "1" {
			eventually(t, 2*time.Second, "write after failover", func() bool { return value(m, "after") == "1" })
		}
	}
}

// 3 and 4. A partitioned minority rejects writes and linearizable reads, serves stale local
// reads, and catches up after the heal; all FSMs end identical.
func TestPartitionAndHeal(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 10000)
	l := c.leader(3 * time.Second)
	set(t, l, "k", "v1")
	eventually(t, 2*time.Second, "v1 everywhere", func() bool {
		for _, m := range c.members {
			if value(m, "k") != "v1" {
				return false
			}
		}
		return true
	})
	minority := c.others(l)[0]
	for _, m := range c.others(minority) {
		c.net.setCut(minority.node.ID(), m.node.ID(), true)
	}
	majority := c.others(minority)
	set(t, c.leader(3*time.Second, majority...), "k", "v2")

	if err := trySet(minority, "k", "minority", 500*time.Millisecond); err == nil {
		t.Fatal("the minority accepted a write")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	if _, err := minority.node.LinearizableRead(ctx); err == nil {
		t.Fatal("the minority served a linearizable read")
	}
	cancel()
	v, _, idx := minority.fsm.Config("k")
	if v != "v1" || idx == 0 {
		t.Fatalf("local read on the minority = %q at %d, want stale v1 with its index", v, idx)
	}

	for _, m := range majority {
		c.net.setCut(minority.node.ID(), m.node.ID(), false)
	}
	eventually(t, 5*time.Second, "minority catches up", func() bool { return value(minority, "k") == "v2" })
	eventually(t, 3*time.Second, "all FSMs identical", func() bool { return identical(t, c.members...) })
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := minority.node.LinearizableRead(ctx); err != nil {
		t.Fatalf("linearizable read after heal: %v", err)
	}
}

// 5. Snapshots and compaction: a lagging node receives a snapshot and ends identical.
func TestSnapshotCatchUp(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 20)
	l := c.leader(3 * time.Second)
	lag := c.others(l)[0]
	for _, m := range c.others(lag) {
		c.net.setCut(lag.node.ID(), m.node.ID(), true)
	}
	for i := range 100 {
		set(t, c.leader(3*time.Second, c.others(lag)...), fmt.Sprintf("k%03d", i), "v")
	}
	if l.node.Status().Snapshot == 0 {
		t.Fatal("the leader took no snapshot after 100 entries with SnapshotCount 20")
	}
	for _, m := range c.others(lag) {
		c.net.setCut(lag.node.ID(), m.node.ID(), false)
	}
	eventually(t, 5*time.Second, "lagging node has every key", func() bool { return value(lag, "k099") == "v" })
	if lag.node.Status().Snapshot == 0 {
		t.Fatal("the lagging node caught up without a snapshot")
	}
	eventually(t, 3*time.Second, "all FSMs identical", func() bool { return identical(t, c.members...) })
}

// 6. A restarted node replays its WAL and snapshot: same state, same raft id, nothing lost.
func TestRestartReplays(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 15)
	l := c.leader(3 * time.Second)
	for i := range 40 {
		set(t, l, fmt.Sprintf("k%02d", i), "v")
	}
	m := c.others(l)[0]
	eventually(t, 10*time.Second, "follower applied everything", func() bool { return value(m, "k39") == "v" })
	id := m.node.ID()
	before := snapshots(t, m)[0]
	c.stop(m)
	c.start(m)
	if m.node.ID() != id {
		t.Fatalf("raft id changed after restart: %x -> %x", id, m.node.ID())
	}
	eventually(t, 5*time.Second, "restarted node replays to the same state", func() bool { return snapshots(t, m)[0] == before })
	set(t, c.leader(3*time.Second), "after-restart", "1")
	eventually(t, 3*time.Second, "restarted node keeps following", func() bool { return value(m, "after-restart") == "1" })

	// A data dir from another node is refused.
	other := c.others(m)[0]
	if _, err := New(c.cfg(m.nodeID, other.dir), fsm.New()); !errors.Is(err, ErrRaftIDMismatch) {
		t.Fatalf("opening node-x with another node's data dir: %v, want ErrRaftIDMismatch", err)
	}
}

// 7. The same log applied twice gives identical snapshots.
func TestFSMDeterminism(t *testing.T) {
	t.Parallel()
	var log [][]byte
	for i := range 50 {
		cmd, _ := fsm.NewSetConfig(fmt.Sprintf("key-%d", i%7), fmt.Sprintf("v%d", i))
		cmd.RequestID = uint64(i + 1)
		b, _ := jsonMarshal(cmd)
		log = append(log, b)
	}
	run := func() string {
		f := fsm.New()
		f.AddMember(1, fsm.Member{RaftID: 3, NodeID: "node-c"}, true)
		f.AddMember(2, fsm.Member{RaftID: 1, NodeID: "node-a"}, true)
		for i, e := range log {
			if _, err := f.Apply(uint64(i+3), e); err != nil {
				t.Fatal(err)
			}
		}
		b, _ := f.Snapshot()
		return string(b)
	}
	if a, b := run(), run(); a != b {
		t.Fatalf("snapshots differ:\n%s\n%s", a, b)
	}
	f := fsm.New()
	if err := f.Restore([]byte(run())); err != nil {
		t.Fatal(err)
	}
	if b, _ := f.Snapshot(); string(b) != run() {
		t.Fatal("restore + snapshot is not the identity")
	}
}

// 8. An unknown command type or version is rejected at propose and never applied.
func TestUnknownCommandRejected(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 10000)
	l := c.leader(3 * time.Second)
	eventually(t, 3*time.Second, "leader applied its own first entry", func() bool {
		st := l.node.Status()
		return st.Commit > 0 && l.node.Applied() == st.Commit
	})
	applied := l.node.Applied()
	for _, cmd := range []fsm.Command{
		{Type: fsm.TypeSetConfig, Version: 99, Payload: []byte(`{"key":"x","value":"y"}`)},
		{Type: "drop_tables", Version: 1, Payload: []byte(`{}`)},
		{Type: fsm.TypeSetConfig, Version: 1, Payload: []byte(`{"value":"no key"}`)},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := l.node.Propose(ctx, cmd)
		cancel()
		if !errors.Is(err, fsm.ErrUnknownCommand) && !errors.Is(err, fsm.ErrInvalidCommand) {
			t.Fatalf("propose %s v%d: %v", cmd.Type, cmd.Version, err)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if value(l, "x") != "" {
		t.Fatal("a rejected command was applied")
	}
	last, err := l.node.storage.LastIndex()
	if err != nil {
		t.Fatal(err)
	}
	if last > applied {
		ents, err := l.node.storage.Entries(applied+1, last+1, math.MaxUint64)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if e.GetType() == raftpb.EntryType_EntryNormal && len(e.GetData()) > 0 {
				t.Fatalf("a rejected command reached the log at index %d", e.GetIndex())
			}
		}
	}
}

// 9. Timeouts and cancellation leave no waiters behind.
func TestNoLeakedWaiters(t *testing.T) {
	t.Parallel()
	c := newCluster(t, 10000)
	l := c.leader(3 * time.Second)
	f := c.others(l)
	for _, m := range f {
		c.net.setCut(l.node.ID(), m.node.ID(), true)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = trySet(l, fmt.Sprintf("timeout-%d", i), "x", 50*time.Millisecond)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			_, _ = l.node.LinearizableRead(ctx)
		}()
	}
	wg.Wait()
	if n := l.node.PendingWaiters(); n != 0 {
		t.Fatalf("%d waiters leaked", n)
	}
}
