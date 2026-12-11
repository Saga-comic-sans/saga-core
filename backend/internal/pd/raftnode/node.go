package raftnode

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.etcd.io/etcd/server/v3/etcdserver/api/snap"
	"go.etcd.io/etcd/server/v3/storage/wal"
	"go.etcd.io/etcd/server/v3/storage/wal/walpb"
	"go.etcd.io/raft/v3"
	"go.etcd.io/raft/v3/raftpb"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"

	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/pkg/json"
)

var (
	ErrStopped        = errors.New("raftnode: stopped")
	ErrRaftIDMismatch = errors.New("raftnode: stored raft id does not match the node id")
)

type Peer struct {
	NodeID string      `json:"node_id"`
	Addr   string      `json:"addr"`
	Member *fsm.Member `json:"-"`
}

type ConfContext struct {
	RequestID uint64      `json:"request_id,omitempty"`
	Member    *fsm.Member `json:"member,omitempty"`
}

type Transport interface {
	Send(msgs []*raftpb.Message)
}

type Config struct {
	NodeID          string
	Peers           []Peer
	DataDir         string
	TickInterval    time.Duration
	HeartbeatTick   int
	ElectionTick    int
	SnapshotCount   uint64
	CatchUpEntries  uint64
	KeepSnapshots   int
	MaxSizePerMsg   uint64
	MaxInflightMsgs int
	Logger          *slog.Logger
	Join            bool
	OnConfChange    func()
}

func (c *Config) defaults() {
	if c.TickInterval <= 0 {
		c.TickInterval = 100 * time.Millisecond
	}
	if c.HeartbeatTick <= 0 {
		c.HeartbeatTick = 3
	}
	if c.ElectionTick <= 0 {
		c.ElectionTick = 30
	}
	if c.SnapshotCount == 0 {
		c.SnapshotCount = 10000
	}
	if c.CatchUpEntries == 0 {
		c.CatchUpEntries = 5000
	}
	if c.KeepSnapshots <= 0 {
		c.KeepSnapshots = 3
	}
	if c.MaxSizePerMsg == 0 {
		c.MaxSizePerMsg = 1 << 20
	}
	if c.MaxInflightMsgs <= 0 {
		c.MaxInflightMsgs = 256
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
}

func RaftID(nodeID string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(nodeID))
	id := h.Sum64()
	if id == 0 {
		id = 1
	}
	return id
}

type applyResult struct {
	res fsm.Result
	err error
}

type Node struct {
	cfg   Config
	id    uint64
	fsm   *fsm.FSM
	log   *slog.Logger
	rnode atomic.Pointer[rawBox]
	rc    *raft.Config

	selfRemoved   bool
	needRestart   bool
	snapAfterConf bool

	storage     *raft.MemoryStorage
	wal         *wal.WAL
	snapshotter *snap.Snapshotter
	snapDir     string

	confState     *raftpb.ConfState
	cs            atomic.Pointer[raftpb.ConfState]
	restarted     bool
	snapshotIndex atomic.Uint64
	appliedIndex  atomic.Uint64

	transport atomic.Pointer[transportBox]

	mu      sync.Mutex
	waiters map[uint64]chan applyResult
	reads   map[string]chan uint64
	applied chan struct{}

	snapReq chan chan error
	stopped atomic.Bool
	done    chan struct{}
	runErr  error
}

type transportBox struct{ t Transport }

type rawBox struct{ n raft.Node }

func (n *Node) rn() raft.Node { return n.rnode.Load().n }

func New(cfg Config, f *fsm.FSM) (*Node, error) {
	cfg.defaults()
	n := &Node{
		cfg: cfg, id: RaftID(cfg.NodeID), fsm: f, log: cfg.Logger.With("raft_id", strconv.FormatUint(RaftID(cfg.NodeID), 16)),
		storage: raft.NewMemoryStorage(), waiters: map[uint64]chan applyResult{}, reads: map[string]chan uint64{},
		applied: make(chan struct{}), snapReq: make(chan chan error), done: make(chan struct{}),
		confState: &raftpb.ConfState{},
	}
	if err := n.checkRaftID(); err != nil {
		return nil, err
	}
	restart, err := n.openStorage()
	if err != nil {
		return nil, err
	}
	n.restarted = restart
	n.cs.Store(n.confState)
	rc := &raft.Config{
		ID:                        n.id,
		ElectionTick:              cfg.ElectionTick,
		HeartbeatTick:             cfg.HeartbeatTick,
		Storage:                   n.storage,
		Applied:                   n.appliedIndex.Load(),
		MaxSizePerMsg:             cfg.MaxSizePerMsg,
		MaxInflightMsgs:           cfg.MaxInflightMsgs,
		MaxUncommittedEntriesSize: 1 << 30,
		PreVote:                   true,
		CheckQuorum:               true,
		StepDownOnRemoval:         true,
		Logger:                    raftLogger{n.log},
	}
	n.rc = rc
	switch {
	case restart, cfg.Join:
		n.rnode.Store(&rawBox{n: raft.RestartNode(rc)})
	default:
		peers := make([]raft.Peer, len(cfg.Peers))
		for i, p := range cfg.Peers {
			m := p.Member
			if m == nil {
				m = &fsm.Member{NodeID: p.NodeID, Addr: p.Addr}
			}
			m.RaftID = RaftID(p.NodeID)
			ctx, err := json.Marshal(ConfContext{Member: m})
			if err != nil {
				return nil, err
			}
			peers[i] = raft.Peer{ID: m.RaftID, Context: ctx}
		}
		n.rnode.Store(&rawBox{n: raft.StartNode(rc, peers)})
	}
	return n, nil
}

func (n *Node) Restarted() bool { return n.restarted }

func (n *Node) restartRaft() error {
	if err := n.snapshot(true); err != nil {
		return err
	}
	old := n.rn()
	old.Stop()
	rc := *n.rc
	rc.Applied = n.appliedIndex.Load()
	n.rnode.Store(&rawBox{n: raft.RestartNode(&rc)})
	n.log.Info("raft restarted after this node was removed and added back (re-admission)", "applied", rc.Applied)
	return nil
}

func (n *Node) setConfState(cs *raftpb.ConfState) {
	n.confState = cs
	n.cs.Store(cs)
}

func (n *Node) ConfState() (voters, learners []uint64) {
	cs := n.cs.Load()
	if cs == nil {
		return nil, nil
	}
	return append([]uint64(nil), cs.GetVoters()...), append([]uint64(nil), cs.GetLearners()...)
}

func (n *Node) TransferLeadership(ctx context.Context, to uint64) {
	n.rn().TransferLeadership(ctx, n.rn().Status().Lead, to)
}

func (n *Node) ProposeConfChange(ctx context.Context, changes []*raftpb.ConfChangeSingle, member *fsm.Member) error {
	if n.stopped.Load() {
		return ErrStopped
	}
	id := randomID()
	cctx, err := json.Marshal(ConfContext{RequestID: id, Member: member})
	if err != nil {
		return err
	}
	ch := make(chan applyResult, 1)
	n.mu.Lock()
	n.waiters[id] = ch
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.waiters, id)
		n.mu.Unlock()
	}()
	cc := &raftpb.ConfChangeV2{Changes: changes, Context: cctx}
	retry := time.NewTicker(confRetry)
	defer retry.Stop()
	propose := true
	for {
		if propose {
			if err := n.rn().ProposeConfChange(ctx, cc); err != nil && !errors.Is(err, raft.ErrProposalDropped) {
				return err
			}
		}
		select {
		case r := <-ch:
			return r.err
		case <-ctx.Done():
			return ctx.Err()
		case <-n.done:
			return ErrStopped
		case <-retry.C:
		}
		if n.confReached(changes) {
			return nil
		}
		st := n.rn().Status()
		propose = st.Lead == n.id && len(n.cs.Load().GetVotersOutgoing()) == 0 && n.appliedIndex.Load() >= st.GetCommit()
	}
}

func (n *Node) confReached(changes []*raftpb.ConfChangeSingle) bool {
	cs := n.cs.Load()
	if cs == nil || len(cs.GetVotersOutgoing()) > 0 {
		return false
	}
	for _, c := range changes {
		id := c.GetNodeId()
		switch c.GetType() {
		case raftpb.ConfChangeType_ConfChangeAddNode:
			if !slices.Contains(cs.GetVoters(), id) {
				return false
			}
		case raftpb.ConfChangeType_ConfChangeAddLearnerNode:
			if !slices.Contains(cs.GetLearners(), id) {
				return false
			}
		case raftpb.ConfChangeType_ConfChangeRemoveNode:
			if slices.Contains(cs.GetVoters(), id) || slices.Contains(cs.GetLearners(), id) {
				return false
			}
		}
	}
	return true
}

const confRetry = 500 * time.Millisecond

func (n *Node) applyConfSingle(idx uint64, typ raftpb.ConfChangeType, id uint64, cctx ConfContext) {
	switch typ {
	case raftpb.ConfChangeType_ConfChangeAddNode, raftpb.ConfChangeType_ConfChangeAddLearnerNode:
		if id == n.id && n.selfRemoved {
			n.selfRemoved, n.needRestart = false, true
		}
		voter := typ == raftpb.ConfChangeType_ConfChangeAddNode
		if cctx.Member != nil && cctx.Member.RaftID == id {
			n.fsm.AddMember(idx, *cctx.Member, voter)
		} else {
			n.fsm.SetVoter(idx, id, voter)
		}
	case raftpb.ConfChangeType_ConfChangeRemoveNode:
		if id == n.id {
			n.selfRemoved = true
		}
		if cctx.Member != nil && cctx.Member.RaftID == id {
			n.fsm.SetVoter(idx, id, false)
		} else {
			n.fsm.RemoveMember(idx, id)
		}
	default:
		n.fsm.MarkApplied(idx)
	}
}

func decodeConfContext(b []byte) ConfContext {
	var c ConfContext
	if len(b) == 0 {
		return c
	}
	if json.Unmarshal(b, &c) == nil && (c.Member != nil || c.RequestID != 0) {
		return c
	}
	var p Peer
	if json.Unmarshal(b, &p) == nil && p.NodeID != "" {
		c.Member = &fsm.Member{NodeID: p.NodeID, Addr: p.Addr}
	}
	return c
}

func (n *Node) ID() uint64 { return n.id }

func (n *Node) SetTransport(t Transport) { n.transport.Store(&transportBox{t: t}) }

func (n *Node) checkRaftID() error {
	if err := os.MkdirAll(n.cfg.DataDir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(n.cfg.DataDir, "raft-id")
	want := strconv.FormatUint(n.id, 16)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return os.WriteFile(path, []byte(want+"\n"), 0o600)
	}
	if err != nil {
		return err
	}
	if got := strings.TrimSpace(string(b)); got != want {
		return fmt.Errorf("%w: %s stored, %s for %s", ErrRaftIDMismatch, got, want, n.cfg.NodeID)
	}
	return nil
}

func (n *Node) openStorage() (restart bool, err error) {
	walDir := filepath.Join(n.cfg.DataDir, "wal")
	n.snapDir = filepath.Join(n.cfg.DataDir, "snap")
	if err := os.MkdirAll(n.snapDir, 0o700); err != nil {
		return false, err
	}
	lg := zap.NewNop()
	n.snapshotter = snap.New(lg, n.snapDir)
	restart = wal.Exist(walDir)
	if !restart {
		w, err := wal.Create(lg, walDir, nil)
		if err != nil {
			return false, fmt.Errorf("create wal: %w", err)
		}
		_ = w.Close()
	}
	walSnaps, err := wal.ValidSnapshotEntries(lg, walDir)
	if err != nil {
		return false, fmt.Errorf("wal snapshots: %w", err)
	}
	snapshot, err := n.snapshotter.LoadNewestAvailable(walSnaps)
	if err != nil && !errors.Is(err, snap.ErrNoSnapshot) {
		return false, fmt.Errorf("load snapshot: %w", err)
	}
	walSnap := &walpb.Snapshot{Index: proto.Uint64(0), Term: proto.Uint64(0)}
	if snapshot != nil {
		md := snapshot.GetMetadata()
		walSnap = &walpb.Snapshot{Index: proto.Uint64(md.GetIndex()), Term: proto.Uint64(md.GetTerm()), ConfState: md.GetConfState()}
	}
	w, err := wal.Open(lg, walDir, walSnap)
	if err != nil {
		return false, fmt.Errorf("open wal: %w", err)
	}
	_, st, ents, err := w.ReadAll()
	if err != nil {
		_ = w.Close()
		return false, fmt.Errorf("read wal: %w", err)
	}
	n.wal = w
	if snapshot != nil {
		if err := n.storage.ApplySnapshot(snapshot); err != nil {
			return false, err
		}
		if err := n.fsm.Restore(snapshot.GetData()); err != nil {
			return false, err
		}
		md := snapshot.GetMetadata()
		n.setConfState(md.GetConfState())
		n.snapshotIndex.Store(md.GetIndex())
		n.appliedIndex.Store(md.GetIndex())
	}
	if st != nil {
		if err := n.storage.SetHardState(st); err != nil {
			return false, err
		}
	}
	if err := n.storage.Append(ents); err != nil {
		return false, err
	}
	return restart, nil
}

// Run drives the node until ctx is done. For each Ready, in this order:
//  1. persist HardState and entries to the WAL (and the snapshot, if any),
//     fsynced: nothing is sent before it is durable ("persist before send");
//  2. apply an incoming snapshot to storage and the FSM;
//  3. append the entries to MemoryStorage;
//  4. send the messages to peers;
//  5. apply committed entries (normal entries and ConfChanges);
//  6. Advance.
func (n *Node) Run(ctx context.Context) error {
	defer close(n.done)
	ticker := time.NewTicker(n.cfg.TickInterval)
	defer ticker.Stop()
	defer n.shutdown()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			n.rn().Tick()
		case done := <-n.snapReq:
			done <- n.snapshot(true)
		case rd := <-n.rn().Ready():
			if err := n.handleReady(rd); err != nil {
				n.log.Error("raft ready failed; stopping", "err", err)
				n.runErr = err
				return err
			}
			if n.needRestart {
				n.needRestart = false
				if err := n.restartRaft(); err != nil {
					n.log.Error("raft restart after re-admission failed; stopping", "err", err)
					n.runErr = err
					return err
				}
			}
		}
	}
}

func (n *Node) handleReady(rd raft.Ready) error {
	if !raft.IsEmptySnap(rd.Snapshot) {
		if err := n.saveSnap(rd.Snapshot); err != nil {
			return fmt.Errorf("save snapshot: %w", err)
		}
	}
	hs := rd.HardState
	if hs == nil {
		hs = &raftpb.HardState{}
	}
	if err := n.wal.Save(hs, rd.Entries); err != nil {
		return fmt.Errorf("save wal: %w", err)
	}
	if rd.HardState != nil && !raft.IsEmptyHardState(rd.HardState) {
		if err := n.storage.SetHardState(rd.HardState); err != nil {
			return fmt.Errorf("set hard state: %w", err)
		}
	}
	if !raft.IsEmptySnap(rd.Snapshot) {
		if err := n.storage.ApplySnapshot(rd.Snapshot); err != nil && !errors.Is(err, raft.ErrSnapOutOfDate) {
			return fmt.Errorf("apply snapshot: %w", err)
		}
		if err := n.fsm.Restore(rd.Snapshot.GetData()); err != nil {
			return err
		}
		md := rd.Snapshot.GetMetadata()
		n.setConfState(md.GetConfState())
		n.snapshotIndex.Store(md.GetIndex())
		n.appliedIndex.Store(md.GetIndex())
		n.signalApplied()
		if n.cfg.OnConfChange != nil {
			n.cfg.OnConfChange()
		}
	}
	if err := n.storage.Append(rd.Entries); err != nil {
		return fmt.Errorf("append entries: %w", err)
	}
	n.send(rd.Messages)
	if err := n.applyEntries(rd.CommittedEntries); err != nil {
		return err
	}
	n.deliverReads(rd.ReadStates)
	force := n.snapAfterConf
	n.snapAfterConf = false
	if err := n.snapshot(force); err != nil {
		n.log.Warn("snapshot failed", "err", err)
	}
	n.rn().Advance()
	return nil
}

func (n *Node) send(msgs []*raftpb.Message) {
	if len(msgs) == 0 {
		return
	}
	if b := n.transport.Load(); b != nil {
		b.t.Send(msgs)
	}
}

func (n *Node) applyEntries(ents []*raftpb.Entry) error {
	confChanged := false
	defer func() {
		if confChanged {
			n.snapAfterConf = true
		}
		if confChanged && n.cfg.OnConfChange != nil {
			n.cfg.OnConfChange()
		}
	}()
	for _, e := range ents {
		idx := e.GetIndex()
		if idx <= n.appliedIndex.Load() {
			continue
		}
		switch e.GetType() {
		case raftpb.EntryType_EntryNormal:
			if len(e.GetData()) == 0 {
				n.fsm.MarkApplied(idx)
				break
			}
			res, err := n.fsm.Apply(idx, e.GetData())
			var head struct {
				RequestID uint64 `json:"request_id"`
			}
			_ = json.Unmarshal(e.GetData(), &head)
			n.notify(head.RequestID, applyResult{res: res, err: err})
		case raftpb.EntryType_EntryConfChange:
			var cc raftpb.ConfChange
			if err := proto.Unmarshal(e.GetData(), &cc); err != nil {
				return fmt.Errorf("conf change %d: %w", idx, err)
			}
			n.setConfState(n.rn().ApplyConfChange(&cc))
			cctx := decodeConfContext(cc.GetContext())
			if cctx.Member != nil && cctx.Member.RaftID == 0 {
				cctx.Member.RaftID = cc.GetNodeId()
			}
			n.applyConfSingle(idx, cc.GetType(), cc.GetNodeId(), cctx)
			n.notify(cctx.RequestID, applyResult{res: fsm.Result{Index: idx}})
			confChanged = true
		case raftpb.EntryType_EntryConfChangeV2:
			var cc raftpb.ConfChangeV2
			if err := proto.Unmarshal(e.GetData(), &cc); err != nil {
				return fmt.Errorf("conf change v2 %d: %w", idx, err)
			}
			n.setConfState(n.rn().ApplyConfChange(&cc))
			cctx := decodeConfContext(cc.GetContext())
			if len(cc.GetChanges()) == 0 {
				n.fsm.MarkApplied(idx)
			}
			for _, ch := range cc.GetChanges() {
				n.applyConfSingle(idx, ch.GetType(), ch.GetNodeId(), cctx)
			}
			n.notify(cctx.RequestID, applyResult{res: fsm.Result{Index: idx}})
			confChanged = true
		default:
			n.fsm.MarkApplied(idx)
		}
		n.appliedIndex.Store(idx)
	}
	if len(ents) > 0 {
		n.signalApplied()
	}
	return nil
}

func (n *Node) snapshot(force bool) error {
	applied := n.appliedIndex.Load()
	if applied <= n.snapshotIndex.Load() || (!force && applied-n.snapshotIndex.Load() < n.cfg.SnapshotCount) {
		return nil
	}
	data, err := n.fsm.Snapshot()
	if err != nil {
		return err
	}
	s, err := n.storage.CreateSnapshot(applied, n.confState, data)
	if err != nil {
		if errors.Is(err, raft.ErrSnapOutOfDate) {
			return nil
		}
		return err
	}
	if err := n.saveSnap(s); err != nil {
		return err
	}
	compact := uint64(1)
	if applied > n.cfg.CatchUpEntries {
		compact = applied - n.cfg.CatchUpEntries
	}
	if err := n.storage.Compact(compact); err != nil && !errors.Is(err, raft.ErrCompacted) {
		return err
	}
	n.snapshotIndex.Store(applied)
	n.purgeSnapshots()
	n.log.Info("snapshot taken", "index", applied, "compacted_to", compact)
	return nil
}

func (n *Node) saveSnap(s *raftpb.Snapshot) error {
	md := s.GetMetadata()
	ws := &walpb.Snapshot{Index: proto.Uint64(md.GetIndex()), Term: proto.Uint64(md.GetTerm()), ConfState: md.GetConfState()}
	if err := n.snapshotter.SaveSnap(s); err != nil {
		return err
	}
	if err := n.wal.SaveSnapshot(ws); err != nil {
		return err
	}
	return n.wal.ReleaseLockTo(md.GetIndex())
}

func (n *Node) purgeSnapshots() {
	files, err := filepath.Glob(filepath.Join(n.snapDir, "*.snap"))
	if err != nil || len(files) <= n.cfg.KeepSnapshots {
		return
	}
	sort.Strings(files)
	for _, f := range files[:len(files)-n.cfg.KeepSnapshots] {
		_ = os.Remove(f)
	}
}

func (n *Node) TriggerSnapshot(ctx context.Context) error {
	done := make(chan error, 1)
	select {
	case n.snapReq <- done:
	case <-ctx.Done():
		return ctx.Err()
	case <-n.done:
		return ErrStopped
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *Node) Step(ctx context.Context, m *raftpb.Message) error {
	if n.stopped.Load() {
		return ErrStopped
	}
	return n.rn().Step(ctx, m)
}

func (n *Node) ReportUnreachable(id uint64) { n.rn().ReportUnreachable(id) }

func (n *Node) ReportSnapshot(id uint64, ok bool) {
	status := raft.SnapshotFinish
	if !ok {
		status = raft.SnapshotFailure
	}
	n.rn().ReportSnapshot(id, status)
}

func (n *Node) Propose(ctx context.Context, cmd fsm.Command) (fsm.Result, error) {
	if err := fsm.Validate(cmd); err != nil {
		return fsm.Result{}, err
	}
	if n.stopped.Load() {
		return fsm.Result{}, ErrStopped
	}
	cmd.RequestID = randomID()
	data, err := json.Marshal(cmd)
	if err != nil {
		return fsm.Result{}, err
	}
	ch := make(chan applyResult, 1)
	n.mu.Lock()
	n.waiters[cmd.RequestID] = ch
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.waiters, cmd.RequestID)
		n.mu.Unlock()
	}()
	if err := n.rn().Propose(ctx, data); err != nil {
		return fsm.Result{}, err
	}
	select {
	case r := <-ch:
		return r.res, r.err
	case <-ctx.Done():
		return fsm.Result{}, ctx.Err()
	case <-n.done:
		return fsm.Result{}, ErrStopped
	}
}

func (n *Node) notify(id uint64, r applyResult) {
	if id == 0 {
		return
	}
	n.mu.Lock()
	ch, ok := n.waiters[id]
	n.mu.Unlock()
	if ok {
		select {
		case ch <- r:
		default:
		}
	}
}

// LinearizableRead returns an applied index at which a read reflects every
// write acknowledged before the call: ReadIndex (raft forwards it to the
// leader), then wait until the local FSM has applied that index.
func (n *Node) LinearizableRead(ctx context.Context) (uint64, error) {
	if n.stopped.Load() {
		return 0, ErrStopped
	}
	rctx := make([]byte, 8)
	binary.BigEndian.PutUint64(rctx, randomID())
	ch := make(chan uint64, 1)
	n.mu.Lock()
	n.reads[string(rctx)] = ch
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.reads, string(rctx))
		n.mu.Unlock()
	}()
	if err := n.rn().ReadIndex(ctx, rctx); err != nil {
		return 0, err
	}
	var index uint64
	select {
	case index = <-ch:
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-n.done:
		return 0, ErrStopped
	}
	return index, n.WaitApplied(ctx, index)
}

func (n *Node) deliverReads(states []raft.ReadState) {
	for _, rs := range states {
		n.mu.Lock()
		ch, ok := n.reads[string(rs.RequestCtx)]
		n.mu.Unlock()
		if ok {
			select {
			case ch <- rs.Index:
			default:
			}
		}
	}
}

func (n *Node) signalApplied() {
	n.mu.Lock()
	close(n.applied)
	n.applied = make(chan struct{})
	n.mu.Unlock()
}

func (n *Node) WaitApplied(ctx context.Context, index uint64) error {
	for {
		n.mu.Lock()
		ch := n.applied
		n.mu.Unlock()
		if n.appliedIndex.Load() >= index {
			return nil
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		case <-n.done:
			return ErrStopped
		}
	}
}

func (n *Node) Applied() uint64 { return n.appliedIndex.Load() }

func (n *Node) PendingWaiters() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.waiters) + len(n.reads)
}

type Status struct {
	ID       uint64 `json:"id"`
	NodeID   string `json:"node_id"`
	Role     string `json:"role"`
	Leader   uint64 `json:"leader"`
	Term     uint64 `json:"term"`
	Commit   uint64 `json:"commit"`
	Applied  uint64 `json:"applied"`
	Snapshot uint64 `json:"snapshot"`
}

func (n *Node) Status() Status {
	st := n.rn().Status()
	return Status{
		ID: n.id, NodeID: n.cfg.NodeID, Role: roleName(st.RaftState), Leader: st.Lead,
		Term: st.GetTerm(), Commit: st.GetCommit(), Applied: n.appliedIndex.Load(), Snapshot: n.snapshotIndex.Load(),
	}
}

func roleName(s raft.StateType) string {
	switch s {
	case raft.StateLeader:
		return "leader"
	case raft.StateCandidate, raft.StatePreCandidate:
		return "candidate"
	default:
		return "follower"
	}
}

func (n *Node) Leader() uint64 { return n.rn().Status().Lead }

func (n *Node) Done() <-chan struct{} { return n.done }

func (n *Node) shutdown() {
	n.stopped.Store(true)
	n.rn().Stop()
	if err := n.wal.Close(); err != nil {
		n.log.Warn("close wal", "err", err)
	}
}

func randomID() uint64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	if id := binary.BigEndian.Uint64(b[:]); id != 0 {
		return id
	}
	return 1
}

func HasState(dataDir string) bool { return wal.Exist(filepath.Join(dataDir, "wal")) }
