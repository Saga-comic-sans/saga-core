package server

import (
	"sort"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/api"
)

const watchTick = time.Second

func (p *pdService) Watch(_ *pdv1.WatchRequest, stream pdv1.PDService_WatchServer) error {
	from, err := caller(stream.Context())
	if err != nil {
		return err
	}
	if from.service != "grpc" || from.node != p.s.cfg.NodeID {
		return status.Errorf(codes.PermissionDenied, "watch is served to the backend of %s only, not %s/%s", p.s.cfg.NodeID, from.node, from.service)
	}
	t := time.NewTicker(watchTick)
	defer t.Stop()
	var last *pdv1.WatchResponse
	for {
		changed := p.s.fsm.Changed()
		snap := p.s.Snapshot()
		if last == nil || !proto.Equal(last, snap) {
			if err := stream.Send(snap); err != nil {
				return err
			}
			last = snap
		}
		select {
		case <-stream.Context().Done():
			return nil
		case <-p.s.done:
			return status.Error(codes.Unavailable, "pd is stopping")
		case <-changed:
		case <-t.C:
		}
	}
}

func (s *Server) Snapshot() *pdv1.WatchResponse {
	ms, idx := s.fsm.Members()
	now := s.cfg.Now()
	out := &pdv1.WatchResponse{AppliedIndex: idx}
	if n := s.Node(); n != nil {
		out.HasLeader = n.Leader() != 0
	}
	for _, m := range ms {
		out.Members = append(out.Members, api.MemberProto(m, now))
	}
	for fp, node := range s.fsm.RevokedList() {
		out.Revoked = append(out.Revoked, &pdv1.Revocation{CaFingerprint: fp, NodeId: node})
	}
	sort.Slice(out.Revoked, func(i, j int) bool { return out.Revoked[i].CaFingerprint < out.Revoked[j].CaFingerprint })
	for _, t := range s.fsm.Transfers() {
		out.Transfers = append(out.Transfers, &pdv1.Transfer{From: t.From, To: t.To, Index: t.Index})
	}
	return out
}
