package server

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"go.etcd.io/raft/v3/raftpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/api"
	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/internal/pd/raftnode"
	"github.com/hikiuzrx/saga/internal/pd/transport"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

const joinTimeout = 10 * time.Second

type pdService struct {
	*api.Server
	s *Server
}

type callerIdentity struct {
	node, service string
	chain         [][]byte
}

func caller(ctx context.Context) (callerIdentity, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return callerIdentity{}, status.Error(codes.Unauthenticated, "no peer")
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.PeerCertificates) == 0 {
		return callerIdentity{}, status.Error(codes.Unauthenticated, "no client certificate")
	}
	node, svc, err := mtls.PeerNodeID(info.State.PeerCertificates[0])
	if err != nil {
		return callerIdentity{}, status.Error(codes.Unauthenticated, err.Error())
	}
	id := callerIdentity{node: node, service: svc}
	for _, c := range info.State.PeerCertificates {
		id.chain = append(id.chain, c.Raw)
	}
	return id, nil
}

func (p *pdService) Join(ctx context.Context, req *pdv1.JoinRequest) (*pdv1.JoinResponse, error) {
	from, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	chain := from.chain
	if len(req.GetForwardedChain()) > 0 {
		m, ok := p.s.fsm.Member(from.node)
		if from.service != "pd" || !ok || m.Status != fsm.StatusApproved {
			return nil, status.Errorf(codes.PermissionDenied, "only a member PD may forward a join (%s/%s)", from.node, from.service)
		}
		chain = req.GetForwardedChain()
	}
	n := p.s.Node()
	if n == nil {
		return nil, status.Error(codes.Unavailable, "pd is starting")
	}
	if n.Status().Role != "leader" {
		return p.s.forwardJoin(ctx, n.Leader(), req, chain)
	}
	return p.s.approve(ctx, req, chain)
}

func (s *Server) forwardJoin(ctx context.Context, leader uint64, req *pdv1.JoinRequest, chain [][]byte) (*pdv1.JoinResponse, error) {
	if leader == 0 {
		return nil, status.Error(codes.Unavailable, "no leader")
	}
	var target fsm.Member
	ms, _ := s.fsm.Members()
	for _, m := range ms {
		if m.RaftID == leader {
			target = m
		}
	}
	if target.Addr == "" {
		return nil, status.Error(codes.Unavailable, "leader address unknown")
	}
	fwd := &pdv1.JoinRequest{
		NodeId: req.GetNodeId(), PdAddr: req.GetPdAddr(), GrpcAddr: req.GetGrpcAddr(), NatsUrl: req.GetNatsUrl(),
		BackupAddr: req.GetBackupAddr(), Profile: req.GetProfile(), ForwardedChain: chain,
	}
	var resp *pdv1.JoinResponse
	err := s.withClient(target.NodeID, target.Addr, func(c pdv1.PDServiceClient) error {
		ctx, cancel := context.WithTimeout(ctx, joinTimeout)
		defer cancel()
		var err error
		resp, err = c.Join(ctx, fwd)
		return err
	})
	if err != nil {
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	return resp, nil
}

func (s *Server) approve(ctx context.Context, req *pdv1.JoinRequest, chainDER [][]byte) (*pdv1.JoinResponse, error) {
	fp, err := s.verifyJoinChain(chainDER, req.GetNodeId())
	if err != nil {
		s.log.Warn("join refused", "node", req.GetNodeId(), "err", err)
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	n := s.Node()
	raftID := raftnode.RaftID(req.GetNodeId())
	if m, ok := s.fsm.Member(req.GetNodeId()); ok {
		if m.Status != fsm.StatusApproved {
			return nil, status.Errorf(codes.PermissionDenied, "%s is %s", req.GetNodeId(), m.Status)
		}
		voters, learners := n.ConfState()
		inConf := contains(voters, raftID) || contains(learners, raftID)
		if inConf && m.CAFingerprint == fp {
			return s.joinResponse(), nil
		}
		if inConf {
			s.log.Info("re-admitting a member with a new intermediate", "node", req.GetNodeId(), "old", m.CAFingerprint, "new", fp)
			keep := m
			keep.CAFingerprint = fp
			rctx, cancel := context.WithTimeout(ctx, joinTimeout)
			err := n.ProposeConfChange(rctx, []*raftpb.ConfChangeSingle{{Type: raftpb.ConfChangeType_ConfChangeRemoveNode.Enum(), NodeId: &raftID}}, &keep)
			cancel()
			if err != nil {
				return nil, api.ToStatus(err)
			}
		}
	}
	member := fsm.Member{
		RaftID: raftID, NodeID: req.GetNodeId(), Addr: req.GetPdAddr(), GRPCAddr: req.GetGrpcAddr(), NATSURL: req.GetNatsUrl(),
		BackupAddr: req.GetBackupAddr(), Status: fsm.StatusApproved, CAFingerprint: fp,
		LeaseExpiresUnixMs: s.cfg.Now().Add(s.cfg.LeaseTTL).UnixMilli(),
	}
	if pr := req.GetProfile(); pr != nil {
		member.Profile = fsm.Profile{Name: pr.GetName(), City: pr.GetCity(), Lat: pr.GetLat(), Lng: pr.GetLng()}
	}
	cctx, cancel := context.WithTimeout(ctx, joinTimeout)
	defer cancel()
	change := []*raftpb.ConfChangeSingle{{Type: raftpb.ConfChangeType_ConfChangeAddLearnerNode.Enum(), NodeId: &raftID}}
	if err := n.ProposeConfChange(cctx, change, &member); err != nil {
		return nil, api.ToStatus(err)
	}
	s.log.Info("node joined as a learner", "node", req.GetNodeId(), "fingerprint", fp)
	return s.joinResponse(), nil
}

func (s *Server) joinResponse() *pdv1.JoinResponse {
	ms, idx := s.fsm.Members()
	now := s.cfg.Now()
	out := &pdv1.JoinResponse{AppliedIndex: idx}
	for _, m := range ms {
		out.Members = append(out.Members, api.MemberProto(m, now))
	}
	return out
}

func (s *Server) verifyJoinChain(chainDER [][]byte, node string) (string, error) {
	if len(chainDER) < 2 {
		return "", errors.New("certificate chain must include the node intermediate")
	}
	certs := make([]*x509.Certificate, len(chainDER))
	for i, b := range chainDER {
		c, err := x509.ParseCertificate(b)
		if err != nil {
			return "", fmt.Errorf("certificate %d: %w", i, err)
		}
		certs[i] = c
	}
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	chains, err := certs[0].Verify(x509.VerifyOptions{
		Roots: s.roots, Intermediates: inter, CurrentTime: s.cfg.Now(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	})
	if err != nil {
		return "", fmt.Errorf("chain does not verify against the root: %w", err)
	}
	gotNode, svc, err := mtls.PeerNodeID(certs[0])
	if err != nil {
		return "", err
	}
	if svc != "pd" || gotNode != node {
		return "", fmt.Errorf("certificate is spiffe://saga/%s/%s, the join claims %s", gotNode, svc, node)
	}
	if len(chains[0]) < 3 {
		return "", errors.New("certificate is not issued by a node intermediate")
	}
	fp := Fingerprint(chains[0][1])
	if who, revoked := s.fsm.Revoked(fp); revoked {
		return "", fmt.Errorf("intermediate of %s is revoked", who)
	}
	return fp, nil
}

func (p *pdService) UpdateProfile(ctx context.Context, req *pdv1.UpdateProfileRequest) (*pdv1.UpdateProfileResponse, error) {
	from, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if from.node != req.GetNodeId() {
		return nil, status.Errorf(codes.PermissionDenied, "%s may only update its own profile", from.node)
	}
	n := p.s.Node()
	if n == nil {
		return nil, status.Error(codes.Unavailable, "pd is starting")
	}
	pr := req.GetProfile()
	cmd, err := fsm.NewCommand(fsm.TypeUpdateProfile, fsm.UpdateProfile{
		NodeID: req.GetNodeId(), Profile: fsm.Profile{Name: pr.GetName(), City: pr.GetCity(), Lat: pr.GetLat(), Lng: pr.GetLng()},
	})
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, api.RequestTimeout)
	defer cancel()
	res, err := n.Propose(ctx, cmd)
	if err != nil {
		return nil, api.ToStatus(err)
	}
	return &pdv1.UpdateProfileResponse{Index: res.Index}, nil
}

func (s *Server) joinViaSeeds(ctx context.Context) (*pdv1.JoinResponse, error) {
	self := s.self()
	req := &pdv1.JoinRequest{
		NodeId: self.NodeID, PdAddr: self.Addr, GrpcAddr: self.GRPCAddr, NatsUrl: self.NATSURL, BackupAddr: self.BackupAddr,
		Profile: &pdv1.Profile{Name: self.Profile.Name, City: self.Profile.City, Lat: self.Profile.Lat, Lng: self.Profile.Lng},
	}
	deadline := time.Now().Add(s.cfg.JoinTimeout)
	wait := 500 * time.Millisecond
	var lastErr error
	for attempt := 1; ; attempt++ {
		for _, seed := range s.cfg.Seeds {
			resp, err := s.joinSeed(ctx, seed, req)
			if err == nil {
				s.log.Info("joined the cluster", "seed", seed.NodeID, "members", len(resp.GetMembers()))
				return resp, nil
			}
			lastErr = err
			s.log.Warn("join attempt failed", "attempt", attempt, "seed", seed.NodeID, "addr", seed.Addr, "err", err)
			if status.Code(err) == codes.PermissionDenied {
				return nil, fmt.Errorf("join refused by %s: %w", seed.NodeID, err)
			}
		}
		if time.Now().Add(wait).After(deadline) {
			return nil, fmt.Errorf("no seed accepted the join within %s: %w", s.cfg.JoinTimeout, lastErr)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, 5*time.Second)
	}
}

func (s *Server) joinSeed(ctx context.Context, seed config.Seed, req *pdv1.JoinRequest) (*pdv1.JoinResponse, error) {
	var resp *pdv1.JoinResponse
	err := s.withClient(seed.NodeID, seed.Addr, func(c pdv1.PDServiceClient) error {
		ctx, cancel := context.WithTimeout(ctx, joinTimeout)
		defer cancel()
		var err error
		resp, err = c.Join(ctx, req, grpc.WaitForReady(false))
		return err
	})
	return resp, err
}

func (s *Server) withClient(node, addr string, fn func(pdv1.PDServiceClient) error) error {
	f := s.cfg.TLS
	tlsCfg, err := mtls.ClientConfig(f.Cert, f.Key, f.Root, transport.ServerName(node), mtls.WithPeerCheck(mtls.RequireService("pd")))
	if err != nil {
		return err
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)))
	if err != nil {
		return err
	}
	defer conn.Close()
	return fn(pdv1.NewPDServiceClient(conn))
}

func contains(ids []uint64, id uint64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

type Revocations struct{ FSM *fsm.FSM }

func (r Revocations) CheckRevocation(chain []*x509.Certificate) error {
	if len(chain) < 3 {
		return nil
	}
	if who, ok := r.FSM.Revoked(Fingerprint(chain[1])); ok {
		return fmt.Errorf("intermediate of %s is revoked", who)
	}
	return nil
}
