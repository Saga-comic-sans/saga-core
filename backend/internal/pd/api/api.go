package api

import (
	"context"
	"errors"
	"time"

	"go.etcd.io/raft/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/internal/pd/raftnode"
)

const RequestTimeout = 5 * time.Second

type Reachability interface {
	Reachable() map[string]bool
}

type Server struct {
	pdv1.UnimplementedPDServiceServer
	Node  *raftnode.Node
	FSM   *fsm.FSM
	Peers Reachability
}

func (s *Server) Ping(context.Context, *pdv1.PingRequest) (*pdv1.PingResponse, error) {
	return &pdv1.PingResponse{PdId: s.Node.Status().NodeID}, nil
}

func (s *Server) SetConfig(ctx context.Context, req *pdv1.SetConfigRequest) (*pdv1.SetConfigResponse, error) {
	cmd, err := fsm.NewSetConfig(req.GetKey(), req.GetValue())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	res, err := s.Node.Propose(ctx, cmd)
	if err != nil {
		return nil, toStatus(err)
	}
	return &pdv1.SetConfigResponse{Index: res.Index}, nil
}

func (s *Server) GetConfig(ctx context.Context, req *pdv1.GetConfigRequest) (*pdv1.GetConfigResponse, error) {
	if err := s.read(ctx, req.GetConsistency()); err != nil {
		return nil, err
	}
	v, ok, idx := s.FSM.Config(req.GetKey())
	return &pdv1.GetConfigResponse{Value: v, Found: ok, AppliedIndex: idx}, nil
}

func (s *Server) Members(ctx context.Context, req *pdv1.MembersRequest) (*pdv1.MembersResponse, error) {
	if err := s.read(ctx, req.GetConsistency()); err != nil {
		return nil, err
	}
	ms, idx := s.FSM.Members()
	out := &pdv1.MembersResponse{AppliedIndex: idx}
	for _, m := range ms {
		out.Members = append(out.Members, &pdv1.Member{RaftId: m.RaftID, NodeId: m.NodeID, Addr: m.Addr})
	}
	return out, nil
}

func (s *Server) Status(context.Context, *pdv1.StatusRequest) (*pdv1.StatusResponse, error) {
	st := s.Node.Status()
	return &pdv1.StatusResponse{
		RaftId: st.ID, NodeId: st.NodeID, Role: st.Role, Leader: st.Leader, Term: st.Term,
		CommitIndex: st.Commit, AppliedIndex: st.Applied, SnapshotIndex: st.Snapshot, PeersReachable: s.Peers.Reachable(),
	}, nil
}

func (s *Server) read(ctx context.Context, c pdv1.Consistency) error {
	if c == pdv1.Consistency_CONSISTENCY_LOCAL {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	if _, err := s.Node.LinearizableRead(ctx); err != nil {
		return toStatus(err)
	}
	return nil
}

func toStatus(err error) error {
	switch {
	case errors.Is(err, fsm.ErrUnknownCommand), errors.Is(err, fsm.ErrInvalidCommand):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, raft.ErrProposalDropped), errors.Is(err, context.DeadlineExceeded), errors.Is(err, raftnode.ErrStopped):
		return status.Error(codes.Unavailable, "no quorum: "+err.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}
