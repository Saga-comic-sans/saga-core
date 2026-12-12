package raftnode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/etcd/server/v3/etcdserver/api/snap"
	"go.etcd.io/etcd/server/v3/storage/wal"
	"go.etcd.io/etcd/server/v3/storage/wal/walpb"
	"go.etcd.io/raft/v3/raftpb"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"

	"github.com/hikiuzrx/saga/internal/pd/fsm"
)

type RecoverReport struct {
	Index     uint64 `json:"index"`
	Term      uint64 `json:"term"`
	OldVoters int    `json:"old_voters"`
	WALBackup string `json:"wal_backup"`
}

var ErrNoState = errors.New("raftnode: no raft state to recover")

func ForceSoleVoter(ctx context.Context, cfg Config) (RecoverReport, error) {
	var rep RecoverReport
	if !HasState(cfg.DataDir) {
		return rep, ErrNoState
	}
	cfg.defaults()
	n, err := New(cfg, fsm.New())
	if err != nil {
		return rep, err
	}
	rctx, cancel := context.WithCancel(ctx)
	go func() { _ = n.Run(rctx) }()
	commit := n.rn().Status().GetCommit()
	deadline := time.Now().Add(time.Minute)
	for n.Applied() < commit {
		if time.Now().After(deadline) {
			cancel()
			<-n.Done()
			return rep, fmt.Errorf("applied %d of %d committed entries", n.Applied(), commit)
		}
		time.Sleep(20 * time.Millisecond)
	}
	voters, _ := n.ConfState()
	rep.OldVoters = len(voters)
	if err := n.TriggerSnapshot(ctx); err != nil {
		cancel()
		<-n.Done()
		return rep, err
	}
	cancel()
	<-n.Done()

	lg := zap.NewNop()
	snapDir, walDir := filepath.Join(cfg.DataDir, "snap"), filepath.Join(cfg.DataDir, "wal")
	ss := snap.New(lg, snapDir)
	s, err := ss.Load()
	if err != nil {
		return rep, fmt.Errorf("load snapshot: %w", err)
	}
	md := s.GetMetadata()
	rep.Index, rep.Term = md.GetIndex(), md.GetTerm()+1
	self := RaftID(cfg.NodeID)
	md.ConfState = &raftpb.ConfState{Voters: []uint64{self}}
	f := fsm.New()
	if err := f.Restore(s.GetData()); err != nil {
		return rep, err
	}
	f.SetSoleVoter(cfg.NodeID)
	if s.Data, err = f.Snapshot(); err != nil {
		return rep, err
	}
	rep.WALBackup = walDir + ".before-recover-" + time.Now().UTC().Format("20060102T150405Z")
	if err := os.Rename(walDir, rep.WALBackup); err != nil {
		return rep, err
	}
	if err := ss.SaveSnap(s); err != nil {
		return rep, err
	}
	w, err := wal.Create(lg, walDir, nil)
	if err != nil {
		return rep, err
	}
	if err := w.SaveSnapshot(&walpb.Snapshot{Index: proto.Uint64(md.GetIndex()), Term: proto.Uint64(md.GetTerm()), ConfState: md.ConfState}); err != nil {
		w.Close()
		return rep, err
	}
	hs := &raftpb.HardState{Term: proto.Uint64(rep.Term), Commit: proto.Uint64(md.GetIndex()), Vote: proto.Uint64(0)}
	if err := w.Save(hs, nil); err != nil {
		w.Close()
		return rep, err
	}
	return rep, w.Close()
}
