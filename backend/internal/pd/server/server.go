package server

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"go.etcd.io/raft/v3/raftpb"
	"google.golang.org/grpc"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/api"
	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/internal/pd/raftnode"
	"github.com/hikiuzrx/saga/internal/pd/transport"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/pkg/json"
)

var (
	ErrBootstrapWithSeeds = errors.New("pd: PD_BOOTSTRAP=true with seeds configured: refusing to create a second cluster")
	ErrNothingToJoin      = errors.New("pd: no raft state, PD_BOOTSTRAP is off and no seeds are configured")
)

type Config struct {
	NodeID        string
	DataDir       string
	Addr          string
	AdvertiseAddr string
	HTTPAddr      string
	AdminAddr     string
	Bootstrap     bool
	Seeds         []config.Seed
	JoinTimeout   time.Duration
	Tick          time.Duration
	HeartbeatTick int
	ElectionTick  int
	SnapshotCount uint64
	LeaseInterval time.Duration
	LeaseTTL      time.Duration
	TLS           transport.TLSFiles
	GRPCAddr      string
	NATSURL       string
	BackupAddr    string
	Profile       fsm.Profile
	Logger        *slog.Logger
	Now           func() time.Time
}

func FromConfig(c config.PD, logger *slog.Logger) Config {
	return Config{
		NodeID: c.NodeID, DataDir: c.DataDir, Addr: c.Addr, AdvertiseAddr: c.AdvertiseAddr, HTTPAddr: c.HTTPAddr,
		AdminAddr: c.AdminAddr, Bootstrap: c.Bootstrap, Seeds: c.Seeds, JoinTimeout: c.JoinTimeout, Tick: c.Tick,
		HeartbeatTick: c.HeartbeatTick, ElectionTick: c.ElectionTick, SnapshotCount: uint64(c.SnapshotCount),
		LeaseInterval: c.LeaseInterval, LeaseTTL: c.LeaseTTL,
		TLS:      transport.TLSFiles{Cert: c.TLSCertFile, Key: c.TLSKeyFile, Root: c.TLSRootFile},
		GRPCAddr: c.GRPCAddr, NATSURL: c.NATSURL, BackupAddr: c.BackupAddr,
		Profile: fsm.Profile{Name: c.Profile.Name, City: c.Profile.City, Lat: c.Profile.Lat, Lng: c.Profile.Lng},
		Logger:  logger,
	}
}

type Server struct {
	cfg             Config
	log             *slog.Logger
	fsm             *fsm.FSM
	node            atomic.Pointer[raftnode.Node]
	tr              *transport.Transport
	roots           *x509.CertPool
	selfFingerprint string

	grpcSrv   *grpc.Server
	grpcLis   net.Listener
	adminLis  net.Listener
	httpLis   net.Listener
	adminSrv  *http.Server
	statusSrv *http.Server

	wg   sync.WaitGroup
	done chan struct{}
}

func New(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.JoinTimeout <= 0 {
		cfg.JoinTimeout = 2 * time.Minute
	}
	if cfg.LeaseInterval <= 0 {
		cfg.LeaseInterval = 10 * time.Second
	}
	if cfg.LeaseTTL <= 0 {
		cfg.LeaseTTL = 30 * time.Second
	}
	roots, err := loadPool(cfg.TLS.Root)
	if err != nil {
		return nil, err
	}
	fp, err := chainFingerprint(cfg.TLS.Cert)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, log: cfg.Logger, fsm: fsm.New(), roots: roots, selfFingerprint: fp, done: make(chan struct{})}
	s.tr = transport.New(transport.Config{
		Self: transport.Peer{NodeID: cfg.NodeID, RaftID: raftnode.RaftID(cfg.NodeID)}, TLS: cfg.TLS,
		Raft: lazyRaft{s}, Logger: cfg.Logger, Revocation: Revocations{FSM: s.fsm},
	})
	return s, nil
}

func (s *Server) Node() *raftnode.Node  { return s.node.Load() }
func (s *Server) FSM() *fsm.FSM         { return s.fsm }
func (s *Server) GRPCAddr() string      { return s.grpcLis.Addr().String() }
func (s *Server) AdminAddr() string     { return s.adminLis.Addr().String() }
func (s *Server) HTTPAddr() string      { return s.httpLis.Addr().String() }
func (s *Server) Done() <-chan struct{} { return s.done }

func (s *Server) self() fsm.Member {
	return fsm.Member{
		RaftID: raftnode.RaftID(s.cfg.NodeID), NodeID: s.cfg.NodeID, Addr: s.cfg.AdvertiseAddr, GRPCAddr: s.cfg.GRPCAddr,
		NATSURL: s.cfg.NATSURL, BackupAddr: s.cfg.BackupAddr, Profile: s.cfg.Profile, Status: fsm.StatusApproved,
		CAFingerprint: s.selfFingerprint,
	}
}

func (s *Server) Start(ctx context.Context) (err error) {
	if err := s.listen(); err != nil {
		s.closeListeners()
		return err
	}
	defer func() {
		if err != nil {
			s.grpcSrv.Stop()
			_ = s.adminSrv.Close()
			_ = s.statusSrv.Close()
			s.closeListeners()
		}
	}()
	if s.cfg.AdvertiseAddr == "" {
		s.cfg.AdvertiseAddr = s.grpcLis.Addr().String()
	}
	go s.serve()

	rc := raftnode.Config{
		NodeID: s.cfg.NodeID, DataDir: s.cfg.DataDir, TickInterval: s.cfg.Tick, HeartbeatTick: s.cfg.HeartbeatTick,
		ElectionTick: s.cfg.ElectionTick, SnapshotCount: s.cfg.SnapshotCount, Logger: s.log, OnConfChange: s.syncPeers,
	}
	switch {
	case raftnode.HasState(s.cfg.DataDir):
		s.log.Info("pd start: existing member, restarting from saved raft state")
		s.tr.SetPeers(s.loadPeers())
	case s.cfg.Bootstrap:
		if len(s.cfg.Seeds) > 0 {
			return ErrBootstrapWithSeeds
		}
		s.log.Info("pd start: bootstrapping a new cluster with this node as the only voter")
		self := s.self()
		rc.Peers = []raftnode.Peer{{NodeID: self.NodeID, Addr: self.Addr, Member: &self}}
	default:
		if len(s.cfg.Seeds) == 0 {
			return ErrNothingToJoin
		}
		resp, err := s.joinViaSeeds(ctx)
		if err != nil {
			return err
		}
		rc.Join = true
		s.setPeers(resp.GetMembers())
	}
	n, err := raftnode.New(rc, s.fsm)
	if err != nil {
		return err
	}
	n.SetTransport(s.tr)
	s.node.Store(n)
	s.tr.Start(ctx)
	s.syncPeers()
	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		if err := n.Run(ctx); err != nil {
			s.log.Error("raft stopped", "err", err)
		}
	}()
	go func() { defer s.wg.Done(); s.renewLeases(ctx) }()
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.syncOwnAddresses(ctx) }()
	go func() {
		<-ctx.Done()
		s.shutdown()
	}()
	return nil
}

func (s *Server) listen() error {
	creds, err := transport.ServerCredentials(s.cfg.TLS, Revocations{FSM: s.fsm})
	if err != nil {
		return err
	}
	s.grpcSrv = grpc.NewServer(transport.ServerOptions(creds)...)
	pdv1.RegisterRaftServiceServer(s.grpcSrv, transport.NewServer(lazyRaft{s}, s.raftPeer, s.log))
	pdv1.RegisterPDServiceServer(s.grpcSrv, &pdService{
		Server: &api.Server{Node: s.Node, FSM: s.fsm, Peers: s.tr, Now: s.cfg.Now}, s: s,
	})
	if s.grpcLis, err = net.Listen("tcp", s.cfg.Addr); err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.Addr, err)
	}
	if s.adminLis, err = net.Listen("tcp", orDefault(s.cfg.AdminAddr, "127.0.0.1:0")); err != nil {
		return fmt.Errorf("listen admin: %w", err)
	}
	if s.httpLis, err = net.Listen("tcp", orDefault(s.cfg.HTTPAddr, "127.0.0.1:0")); err != nil {
		return fmt.Errorf("listen http: %w", err)
	}
	if s.adminSrv, err = s.adminServer(); err != nil {
		return err
	}
	s.statusSrv = &http.Server{Handler: s.statusMux(), ReadHeaderTimeout: 5 * time.Second}
	return nil
}

func (s *Server) closeListeners() {
	for _, l := range []net.Listener{s.grpcLis, s.adminLis, s.httpLis} {
		if l != nil {
			_ = l.Close()
		}
	}
}

func (s *Server) serve() {
	go func() { _ = s.grpcSrv.Serve(s.grpcLis) }()
	go func() { _ = s.adminSrv.ServeTLS(s.adminLis, "", "") }()
	go func() { _ = s.statusSrv.Serve(s.httpLis) }()
	s.log.Info("pd listening", "grpc", s.grpcLis.Addr().String(), "admin", s.adminLis.Addr().String(), "http", s.httpLis.Addr().String())
}

func (s *Server) shutdown() {
	sctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.adminSrv.Shutdown(sctx)
	_ = s.statusSrv.Shutdown(sctx)
	stopped := make(chan struct{})
	go func() { s.grpcSrv.GracefulStop(); close(stopped) }()
	select {
	case <-stopped:
	case <-sctx.Done():
		s.grpcSrv.Stop()
	}
	s.wg.Wait()
	close(s.done)
}

func (s *Server) syncPeers() {
	ms, _ := s.fsm.Members()
	if len(ms) == 0 {
		return
	}
	var peers []transport.Peer
	for _, m := range ms {
		if m.Status == fsm.StatusApproved && m.NodeID != s.cfg.NodeID && m.Addr != "" {
			peers = append(peers, transport.Peer{NodeID: m.NodeID, RaftID: m.RaftID, Addr: m.Addr})
		}
	}
	s.tr.SetPeers(peers)
	s.savePeers(peers)
}

func (s *Server) peersFile() string { return filepath.Join(s.cfg.DataDir, "peers.json") }

func (s *Server) savePeers(peers []transport.Peer) {
	b, err := json.Marshal(peers)
	if err == nil {
		tmp := s.peersFile() + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, s.peersFile())
		}
	}
	if err != nil {
		s.log.Warn("save peers", "err", err)
	}
}

func (s *Server) loadPeers() []transport.Peer {
	var peers []transport.Peer
	if b, err := os.ReadFile(s.peersFile()); err == nil {
		_ = json.Unmarshal(b, &peers)
	}
	return peers
}

func (s *Server) setPeers(ms []*pdv1.Member) {
	var peers []transport.Peer
	for _, m := range ms {
		if m.GetStatus() == fsm.StatusApproved && m.GetNodeId() != s.cfg.NodeID && m.GetAddr() != "" {
			peers = append(peers, transport.Peer{NodeID: m.GetNodeId(), RaftID: m.GetRaftId(), Addr: m.GetAddr()})
		}
	}
	s.tr.SetPeers(peers)
	if err := os.MkdirAll(s.cfg.DataDir, 0o700); err == nil {
		s.savePeers(peers)
	}
}

func (s *Server) renewLeases(ctx context.Context) {
	t := time.NewTicker(s.cfg.LeaseInterval)
	defer t.Stop()
	renew := func() {
		n := s.Node()
		m, ok := s.fsm.Member(s.cfg.NodeID)
		if n == nil || !ok || m.Status != fsm.StatusApproved {
			return
		}
		cmd, _ := fsm.NewCommand(fsm.TypeRenewLease, fsm.RenewLease{
			NodeID: s.cfg.NodeID, RenewedUnixMs: s.cfg.Now().UnixMilli(), TTLMs: s.cfg.LeaseTTL.Milliseconds(),
		})
		pctx, cancel := context.WithTimeout(ctx, s.cfg.LeaseInterval)
		defer cancel()
		if _, err := n.Propose(pctx, cmd); err != nil && ctx.Err() == nil {
			s.log.Debug("lease renewal failed", "err", err)
		}
	}
	renew()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			renew()
		}
	}
}

func (s *Server) syncOwnAddresses(ctx context.Context) {
	want := s.self()
	t := time.NewTicker(s.cfg.LeaseInterval)
	defer t.Stop()
	for {
		n := s.Node()
		m, ok := s.fsm.Member(s.cfg.NodeID)
		if n != nil && ok && m.Status == fsm.StatusApproved {
			if m.Addr == want.Addr && m.GRPCAddr == want.GRPCAddr && m.NATSURL == want.NATSURL && m.BackupAddr == want.BackupAddr {
				return
			}
			cmd, _ := fsm.NewCommand(fsm.TypeUpdateAddrs, fsm.UpdateAddresses{
				NodeID: want.NodeID, Addr: want.Addr, GRPCAddr: want.GRPCAddr, NATSURL: want.NATSURL, BackupAddr: want.BackupAddr,
			})
			pctx, cancel := context.WithTimeout(ctx, api.RequestTimeout)
			if _, err := n.Propose(pctx, cmd); err == nil {
				s.log.Info("own member addresses updated", "grpc", want.GRPCAddr, "nats", want.NATSURL, "backup", want.BackupAddr)
			}
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) statusMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		out := map[string]string{"node_id": s.cfg.NodeID, "data_dir": "ok", "raft": "ok"}
		code := http.StatusOK
		if err := checkWritable(s.cfg.DataDir); err != nil {
			out["data_dir"], code = err.Error(), http.StatusServiceUnavailable
		}
		n := s.Node()
		if n == nil {
			out["raft"], code = "starting", http.StatusServiceUnavailable
		} else {
			select {
			case <-n.Done():
				out["raft"], code = "stopped", http.StatusServiceUnavailable
			default:
			}
		}
		json.Write(w, code, out)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		n := s.Node()
		if n == nil {
			json.Error(w, http.StatusServiceUnavailable, "starting")
			return
		}
		st := n.Status()
		voters, learners := n.ConfState()
		json.Write(w, http.StatusOK, map[string]any{
			"id": st.ID, "node_id": st.NodeID, "role": st.Role, "leader": st.Leader, "leader_node": s.nodeOf(st.Leader),
			"term": st.Term, "commit_index": st.Commit, "applied_index": st.Applied, "snapshot_index": st.Snapshot,
			"voters": s.nodesOf(voters), "learners": s.nodesOf(learners),
			"peers_reachable": s.tr.Reachable(), "peers": s.tr.Stats(),
		})
	})
	mux.HandleFunc("GET /backups", func(w http.ResponseWriter, _ *http.Request) {
		json.Write(w, http.StatusOK, map[string]any{"backups": s.fsm.Backups()})
	})
	mux.HandleFunc("GET /members", func(w http.ResponseWriter, _ *http.Request) {
		ms, idx := s.fsm.Members()
		now := s.cfg.Now()
		out := make([]map[string]any, 0, len(ms))
		for _, m := range ms {
			out = append(out, map[string]any{
				"raft_id": m.RaftID, "node_id": m.NodeID, "addr": m.Addr, "grpc_addr": m.GRPCAddr, "nats_url": m.NATSURL,
				"backup_addr": m.BackupAddr, "profile": m.Profile, "status": m.Status, "voter": m.Voter,
				"ca_fingerprint": m.CAFingerprint, "lease_expires_unix_ms": m.LeaseExpiresUnixMs, "down": api.IsDown(m, now),
			})
		}
		json.Write(w, http.StatusOK, map[string]any{"members": out, "applied_index": idx, "transfers": s.fsm.Transfers()})
	})
	return mux
}

func (s *Server) raftPeer(node string) (uint64, bool) {
	if m, ok := s.fsm.Member(node); ok && m.Status != fsm.StatusApproved {
		return 0, false
	}
	return raftnode.RaftID(node), true
}

func (s *Server) nodeOf(id uint64) string {
	ms, _ := s.fsm.Members()
	for _, m := range ms {
		if m.RaftID == id {
			return m.NodeID
		}
	}
	return ""
}

func (s *Server) nodesOf(ids []uint64) []string {
	out := []string{}
	for _, id := range ids {
		out = append(out, s.nodeOf(id))
	}
	return out
}

type lazyRaft struct{ s *Server }

func (l lazyRaft) Step(ctx context.Context, m *raftpb.Message) error {
	n := l.s.Node()
	if n == nil {
		return raftnode.ErrStopped
	}
	return n.Step(ctx, m)
}

func (l lazyRaft) ReportUnreachable(id uint64) {
	if n := l.s.Node(); n != nil {
		n.ReportUnreachable(id)
	}
}

func (l lazyRaft) ReportSnapshot(id uint64, ok bool) {
	if n := l.s.Node(); n != nil {
		n.ReportSnapshot(id, ok)
	}
}

func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return hex.EncodeToString(sum[:])
}

func chainFingerprint(chainFile string) (string, error) {
	b, err := os.ReadFile(chainFile)
	if err != nil {
		return "", err
	}
	var certs []*x509.Certificate
	for {
		var blk *pem.Block
		blk, b = pem.Decode(b)
		if blk == nil {
			break
		}
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			return "", err
		}
		certs = append(certs, c)
	}
	if len(certs) < 2 {
		return "", fmt.Errorf("%s: want the service certificate followed by its intermediate", chainFile)
	}
	return Fingerprint(certs[1]), nil
}

func loadPool(file string) (*x509.CertPool, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(b) {
		return nil, fmt.Errorf("%s: no certificate", file)
	}
	return pool, nil
}

func checkWritable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	p := filepath.Join(dir, ".healthz")
	if err := os.WriteFile(p, []byte("ok"), 0o600); err != nil {
		return err
	}
	return os.Remove(p)
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
