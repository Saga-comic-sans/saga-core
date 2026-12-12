package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"go.etcd.io/raft/v3/raftpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

const (
	chunkSize   = 256 << 10
	queueSize   = 4096
	ackEvery    = 500 * time.Millisecond
	stallAfter  = 5 * time.Second
	watchPeriod = time.Second
)

type Raft interface {
	Step(ctx context.Context, m *raftpb.Message) error
	ReportUnreachable(id uint64)
	ReportSnapshot(id uint64, ok bool)
}

type Peer struct {
	NodeID string
	RaftID uint64
	Addr   string
}

type TLSFiles struct{ Cert, Key, Root string }

type Config struct {
	Self       Peer
	Peers      []Peer
	TLS        TLSFiles
	Raft       Raft
	Logger     *slog.Logger
	Revocation mtls.RevocationChecker
}

type Transport struct {
	cfg   Config
	mu    sync.RWMutex
	ctx   context.Context
	peers map[uint64]*peerLink
}

type peerLink struct {
	peer      Peer
	queue     chan *raftpb.Message
	active    atomic.Bool
	reachable atomic.Bool
	conn      atomic.Pointer[grpc.ClientConn]
	t         *Transport
	log       *slog.Logger
	cancel    context.CancelFunc

	sent     atomic.Uint64
	acked    atomic.Uint64
	sessions atomic.Uint64
	lastErr  atomic.Pointer[string]
}

type PeerStats struct {
	Reachable bool   `json:"reachable"`
	Sent      uint64 `json:"sent"`
	Acked     uint64 `json:"acked"`
	Sessions  uint64 `json:"sessions"`
	LastError string `json:"last_error,omitempty"`
}

func New(cfg Config) *Transport {
	return &Transport{cfg: cfg, peers: map[uint64]*peerLink{}}
}

func (t *Transport) Start(ctx context.Context) {
	t.mu.Lock()
	t.ctx = ctx
	t.mu.Unlock()
	t.SetPeers(t.cfg.Peers)
}

func (t *Transport) SetPeers(peers []Peer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ctx == nil {
		t.cfg.Peers = peers
		return
	}
	want := map[uint64]Peer{}
	for _, p := range peers {
		if p.RaftID != t.cfg.Self.RaftID && p.Addr != "" {
			want[p.RaftID] = p
		}
	}
	for id, link := range t.peers {
		if np, ok := want[id]; !ok || np.Addr != link.peer.Addr {
			link.cancel()
			delete(t.peers, id)
		}
	}
	for id, p := range want {
		if _, ok := t.peers[id]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(t.ctx)
		link := &peerLink{peer: p, queue: make(chan *raftpb.Message, queueSize), t: t, log: t.cfg.Logger.With("peer", p.NodeID), cancel: cancel}
		t.peers[id] = link
		go link.run(ctx)
	}
}

func (t *Transport) Lookup(node string) (uint64, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for id, l := range t.peers {
		if l.peer.NodeID == node {
			return id, true
		}
	}
	return 0, false
}

func (t *Transport) Send(msgs []*raftpb.Message) {
	for _, m := range msgs {
		t.mu.RLock()
		p, ok := t.peers[m.GetTo()]
		t.mu.RUnlock()
		if !ok {
			continue
		}
		if !p.active.Load() {
			p.drop(m)
			continue
		}
		select {
		case p.queue <- m:
		default:
			t.cfg.Logger.Warn("raft queue full, dropping message", "peer", p.peer.NodeID, "type", m.GetType().String())
			p.drop(m)
		}
	}
}

func (t *Transport) Reachable() map[string]bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := map[string]bool{}
	for _, p := range t.peers {
		out[p.peer.NodeID] = p.isReachable()
	}
	return out
}

func (t *Transport) Stats() map[string]PeerStats {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := map[string]PeerStats{}
	for _, p := range t.peers {
		st := PeerStats{Reachable: p.isReachable(), Sent: p.sent.Load(), Acked: p.acked.Load(), Sessions: p.sessions.Load()}
		if e := p.lastErr.Load(); e != nil {
			st.LastError = *e
		}
		out[p.peer.NodeID] = st
	}
	return out
}

func (p *peerLink) isReachable() bool {
	c := p.conn.Load()
	return p.reachable.Load() && c != nil && c.GetState() == connectivity.Ready
}

func (p *peerLink) drop(m *raftpb.Message) {
	p.t.cfg.Raft.ReportUnreachable(m.GetTo())
	if m.GetType() == raftpb.MessageType_MsgSnap {
		p.t.cfg.Raft.ReportSnapshot(m.GetTo(), false)
	}
}

func (p *peerLink) drain() {
	for {
		select {
		case m := <-p.queue:
			p.drop(m)
		default:
			return
		}
	}
}

func (p *peerLink) run(ctx context.Context) {
	wait := 200 * time.Millisecond
	for ctx.Err() == nil {
		p.sessions.Add(1)
		err := p.session(ctx)
		p.active.Store(false)
		p.reachable.Store(false)
		p.conn.Store(nil)
		p.drain()
		if err != nil {
			msg := err.Error()
			p.lastErr.Store(&msg)
		}
		if ctx.Err() != nil {
			return
		}
		p.log.Debug("raft stream to peer ended", "err", err, "retry_in", wait)
		p.t.cfg.Raft.ReportUnreachable(p.peer.RaftID)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, time.Second)
		if err == nil {
			wait = 200 * time.Millisecond
		}
	}
}

func (p *peerLink) session(ctx context.Context) error {
	if _, _, err := net.SplitHostPort(p.peer.Addr); err != nil {
		return err
	}
	f := p.t.cfg.TLS
	tlsCfg, err := mtls.ClientConfig(f.Cert, f.Key, f.Root, ServerName(p.peer.NodeID), p.t.clientOptions()...)
	if err != nil {
		return err
	}
	conn, err := grpc.NewClient(p.peer.Addr,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 5 * time.Second, Timeout: 5 * time.Second, PermitWithoutStream: true}),
	)
	if err != nil {
		return err
	}
	defer conn.Close()
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := pdv1.NewRaftServiceClient(conn).Stream(sctx)
	if err != nil {
		return err
	}
	p.conn.Store(conn)
	p.reachable.Store(true)
	p.active.Store(true)

	var sentInSession, ackedInSession atomic.Uint64
	var lastAck atomic.Int64
	lastAck.Store(time.Now().UnixNano())
	recvErr := make(chan error, 1)
	go func() {
		for {
			resp, err := stream.Recv()
			if err != nil {
				recvErr <- err
				return
			}
			lastAck.Store(time.Now().UnixNano())
			if r := resp.GetReceived(); r > ackedInSession.Load() {
				p.acked.Add(r - ackedInSession.Load())
				ackedInSession.Store(r)
			}
			if resp.GetSnapshotIndex() > 0 {
				p.t.cfg.Raft.ReportSnapshot(p.peer.RaftID, resp.GetOk())
			}
		}
	}()
	stalled := make(chan struct{})
	go func() {
		t := time.NewTicker(watchPeriod)
		defer t.Stop()
		for {
			select {
			case <-sctx.Done():
				return
			case <-t.C:
				unacked := sentInSession.Load() > ackedInSession.Load()
				if unacked && time.Since(time.Unix(0, lastAck.Load())) > stallAfter {
					close(stalled)
					cancel()
					return
				}
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			_ = stream.CloseSend()
			return nil
		case <-stalled:
			return errors.New("peer stopped acknowledging messages")
		case err := <-recvErr:
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		case m := <-p.queue:
			if err := send(stream, m); err != nil {
				if m.GetType() == raftpb.MessageType_MsgSnap {
					p.t.cfg.Raft.ReportSnapshot(p.peer.RaftID, false)
				}
				select {
				case <-stalled:
					return errors.New("peer stopped acknowledging messages")
				default:
				}
				return err
			}
			sentInSession.Add(1)
			p.sent.Add(1)
		}
	}
}

func send(stream pdv1.RaftService_StreamClient, m *raftpb.Message) error {
	data, err := proto.Marshal(m)
	if err != nil {
		return err
	}
	for off := 0; ; off += chunkSize {
		end := min(off+chunkSize, len(data))
		if err := stream.Send(&pdv1.StreamRequest{Data: data[off:end], Last: end == len(data)}); err != nil {
			return err
		}
		if end == len(data) {
			return nil
		}
	}
}

type Server struct {
	pdv1.UnimplementedRaftServiceServer
	raft   Raft
	lookup func(node string) (uint64, bool)
	log    *slog.Logger
}

func NewServer(r Raft, lookup func(node string) (uint64, bool), logger *slog.Logger) *Server {
	return &Server{raft: r, lookup: lookup, log: logger}
}

func ServerName(node string) string { return "pd." + node + ".saga" }

func (t *Transport) clientOptions() []mtls.Option {
	opts := []mtls.Option{mtls.WithPeerCheck(mtls.RequireService("pd"))}
	if t.cfg.Revocation != nil {
		opts = append(opts, mtls.WithRevocation(t.cfg.Revocation))
	}
	return opts
}

func (s *Server) Stream(stream pdv1.RaftService_StreamServer) error {
	from, err := s.identify(stream.Context())
	if err != nil {
		return err
	}
	var buf []byte
	var received atomic.Uint64
	snapAcks := make(chan *pdv1.StreamResponse, 8)
	sendErr := make(chan error, 1)
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()
	go func() {
		t := time.NewTicker(ackEvery / 2)
		defer t.Stop()
		var sent uint64
		for {
			var resp *pdv1.StreamResponse
			select {
			case <-ctx.Done():
				return
			case resp = <-snapAcks:
			case <-t.C:
				if r := received.Load(); r > sent {
					resp = &pdv1.StreamResponse{Received: r}
				}
			}
			if resp == nil {
				continue
			}
			if err := stream.Send(resp); err != nil {
				sendErr <- err
				return
			}
			sent = max(sent, resp.GetReceived())
		}
	}()
	for {
		select {
		case err := <-sendErr:
			return err
		default:
		}
		req, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		buf = append(buf, req.GetData()...)
		if !req.GetLast() {
			if len(buf) > 512<<20 {
				return status.Error(codes.ResourceExhausted, "raft message too large")
			}
			continue
		}
		var m raftpb.Message
		err = proto.Unmarshal(buf, &m)
		buf = nil
		if err != nil {
			return status.Errorf(codes.InvalidArgument, "raft message: %v", err)
		}
		if m.GetFrom() != from {
			s.log.Warn("raft message with a forged sender", "claimed", m.GetFrom(), "cert_raft_id", from)
			return status.Error(codes.PermissionDenied, "message sender does not match the certificate")
		}
		stepErr := s.raft.Step(stream.Context(), &m)
		r := received.Add(1)
		if m.GetType() == raftpb.MessageType_MsgSnap {
			idx := m.GetSnapshot().GetMetadata().GetIndex()
			select {
			case snapAcks <- &pdv1.StreamResponse{SnapshotIndex: idx, Ok: stepErr == nil, Received: r}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

func (s *Server) identify(ctx context.Context) (uint64, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return 0, status.Error(codes.Unauthenticated, "no peer")
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.PeerCertificates) == 0 {
		return 0, status.Error(codes.Unauthenticated, "no client certificate")
	}
	node, svc, err := mtls.PeerNodeID(info.State.PeerCertificates[0])
	if err != nil {
		return 0, status.Error(codes.Unauthenticated, err.Error())
	}
	if svc != "pd" {
		return 0, status.Errorf(codes.PermissionDenied, "%s/%s may not join the raft stream", node, svc)
	}
	id, ok := s.lookup(node)
	if !ok {
		return 0, status.Errorf(codes.PermissionDenied, "%s is not a member", node)
	}
	return id, nil
}

func ServerCredentials(f TLSFiles, rev mtls.RevocationChecker) (credentials.TransportCredentials, error) {
	opts := []mtls.Option{mtls.WithPeerCheck(mtls.RequireService("pd", "grpc", "backup"))}
	if rev != nil {
		opts = append(opts, mtls.WithRevocation(rev))
	}
	cfg, err := mtls.ServerConfig(f.Cert, f.Key, f.Root, opts...)
	if err != nil {
		return nil, fmt.Errorf("pd tls: %w", err)
	}
	return credentials.NewTLS(cfg), nil
}

func ServerOptions(creds credentials.TransportCredentials) []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.Creds(creds),
		grpc.MaxRecvMsgSize(4 << 20),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 4 * time.Second, PermitWithoutStream: true}),
		grpc.KeepaliveParams(keepalive.ServerParameters{Time: 5 * time.Second, Timeout: 5 * time.Second}),
	}
}
