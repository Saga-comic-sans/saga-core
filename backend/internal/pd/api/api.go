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
	Node  func() *raftnode.Node
	FSM   *fsm.FSM
	Peers Reachability
	Now   func() time.Time
}

func (s *Server) node() (*raftnode.Node, error) {
	n := s.Node()
	if n == nil {
		return nil, status.Error(codes.Unavailable, "pd is starting")
	}
	return n, nil
}

func MemberProto(m fsm.Member, now time.Time) *pdv1.Member {
	return &pdv1.Member{
		RaftId: m.RaftID, NodeId: m.NodeID, Addr: m.Addr, GrpcAddr: m.GRPCAddr, NatsUrl: m.NATSURL, BackupAddr: m.BackupAddr,
		Profile: &pdv1.Profile{Name: m.Profile.Name, City: m.Profile.City, Lat: m.Profile.Lat, Lng: m.Profile.Lng},
		Status:  m.Status, Voter: m.Voter, CaFingerprint: m.CAFingerprint, LeaseExpiresUnixMs: m.LeaseExpiresUnixMs,
		Down: IsDown(m, now),
	}
}

func IsDown(m fsm.Member, now time.Time) bool {
	return m.Status == fsm.StatusApproved && now.UnixMilli() > m.LeaseExpiresUnixMs
}

func (s *Server) Ping(context.Context, *pdv1.PingRequest) (*pdv1.PingResponse, error) {
	n, err := s.node()
	if err != nil {
		return nil, err
	}
	return &pdv1.PingResponse{PdId: n.Status().NodeID}, nil
}

func (s *Server) SetConfig(ctx context.Context, req *pdv1.SetConfigRequest) (*pdv1.SetConfigResponse, error) {
	cmd, err := fsm.NewSetConfig(req.GetKey(), req.GetValue())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	n, err := s.node()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	res, err := n.Propose(ctx, cmd)
	if err != nil {
		return nil, ToStatus(err)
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
	now := s.Now()
	for _, m := range ms {
		out.Members = append(out.Members, MemberProto(m, now))
	}
	return out, nil
}

func (s *Server) Status(context.Context, *pdv1.StatusRequest) (*pdv1.StatusResponse, error) {
	n, err := s.node()
	if err != nil {
		return nil, err
	}
	st := n.Status()
	return &pdv1.StatusResponse{
		RaftId: st.ID, NodeId: st.NodeID, Role: st.Role, Leader: st.Leader, Term: st.Term,
		CommitIndex: st.Commit, AppliedIndex: st.Applied, SnapshotIndex: st.Snapshot, PeersReachable: s.Peers.Reachable(),
	}, nil
}

func (s *Server) read(ctx context.Context, c pdv1.Consistency) error {
	if c == pdv1.Consistency_CONSISTENCY_LOCAL {
		return nil
	}
	n, err := s.node()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	if _, err := n.LinearizableRead(ctx); err != nil {
		return ToStatus(err)
	}
	return nil
}

func ToStatus(err error) error {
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
