package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"google.golang.org/grpc"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/api"
	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/internal/pd/raftnode"
	"github.com/hikiuzrx/saga/internal/pd/transport"
	"github.com/hikiuzrx/saga/internal/platform/config"
	"github.com/hikiuzrx/saga/internal/platform/log"
	"github.com/hikiuzrx/saga/pkg/json"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probe("http://127.0.0.1" + addrPort(os.Getenv("HTTP_ADDR"), ":7080") + "/healthz"))
	}

	cfg, err := config.LoadPD()
	if err != nil {
		log.New("pd", "info").Error("config", "err", err)
		os.Exit(1)
	}
	logger := log.New("pd", cfg.LogLevel).With("node_id", cfg.NodeID)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	peers := make([]raftnode.Peer, len(cfg.InitialPeers))
	tpeers := make([]transport.Peer, len(cfg.InitialPeers))
	for i, p := range cfg.InitialPeers {
		peers[i] = raftnode.Peer{NodeID: p.NodeID, Addr: p.Addr}
		tpeers[i] = transport.Peer{NodeID: p.NodeID, RaftID: raftnode.RaftID(p.NodeID), Addr: p.Addr}
	}
	state := fsm.New()
	node, err := raftnode.New(raftnode.Config{
		NodeID: cfg.NodeID, Peers: peers, DataDir: cfg.DataDir, TickInterval: cfg.Tick,
		HeartbeatTick: cfg.HeartbeatTick, ElectionTick: cfg.ElectionTick, SnapshotCount: uint64(cfg.SnapshotCount),
		Logger: logger,
	}, state)
	if err != nil {
		logger.Error("raft node", "err", err)
		os.Exit(1)
	}
	tlsFiles := transport.TLSFiles{Cert: cfg.TLSCertFile, Key: cfg.TLSKeyFile, Root: cfg.TLSRootFile}
	tr := transport.New(transport.Config{
		Self: transport.Peer{NodeID: cfg.NodeID, RaftID: node.ID()}, Peers: tpeers, TLS: tlsFiles, Raft: node, Logger: logger,
	})
	node.SetTransport(tr)

	creds, err := transport.ServerCredentials(tlsFiles)
	if err != nil {
		logger.Error("tls", "err", err)
		os.Exit(1)
	}
	grpcSrv := grpc.NewServer(transport.ServerOptions(creds)...)
	pdv1.RegisterRaftServiceServer(grpcSrv, transport.NewServer(node, tpeers, logger))
	apiSrv := &api.Server{Node: node, FSM: state, Peers: tr}
	pdv1.RegisterPDServiceServer(grpcSrv, apiSrv)
	lis, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		logger.Error("listen", "addr", cfg.Addr, "err", err)
		os.Exit(1)
	}
	go func() {
		if err := grpcSrv.Serve(lis); err != nil {
			logger.Error("grpc server", "err", err)
		}
	}()
	tr.Start(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- node.Run(ctx) }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		out := map[string]string{"node_id": cfg.NodeID, "data_dir": "ok", "raft": "ok"}
		code := http.StatusOK
		if err := checkWritable(cfg.DataDir); err != nil {
			out["data_dir"], code = err.Error(), http.StatusServiceUnavailable
		}
		select {
		case <-node.Done():
			out["raft"], code = "stopped", http.StatusServiceUnavailable
		default:
		}
		json.Write(w, code, out)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		st, _ := apiSrv.Status(r.Context(), &pdv1.StatusRequest{})
		json.Write(w, http.StatusOK, map[string]any{
			"id": st.GetRaftId(), "node_id": st.GetNodeId(), "role": st.GetRole(), "leader": st.GetLeader(),
			"leader_node": leaderNode(st.GetLeader(), cfg.InitialPeers), "term": st.GetTerm(),
			"commit_index": st.GetCommitIndex(), "applied_index": st.GetAppliedIndex(),
			"snapshot_index": st.GetSnapshotIndex(), "peers_reachable": st.GetPeersReachable(),
			"peers": tr.Stats(),
		})
	})
	mux.HandleFunc("GET /members", func(w http.ResponseWriter, r *http.Request) {
		ms, idx := state.Members()
		json.Write(w, http.StatusOK, map[string]any{"members": ms, "applied_index": idx})
	})

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		select {
		case <-ctx.Done():
		case err := <-runErr:
			if err != nil {
				logger.Error("raft stopped", "err", err)
			}
		}
		grpcSrv.GracefulStop()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	logger.Info("pd listening", "grpc", cfg.Addr, "http", cfg.HTTPAddr, "raft_id", node.ID())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("http server", "err", err)
		os.Exit(1)
	}
	<-node.Done()
}

func leaderNode(id uint64, peers []config.PDPeer) string {
	for _, p := range peers {
		if raftnode.RaftID(p.NodeID) == id {
			return p.NodeID
		}
	}
	return ""
}

func checkWritable(dir string) error {
	p := filepath.Join(dir, ".healthz")
	if err := os.WriteFile(p, []byte("ok"), 0o600); err != nil {
		return err
	}
	return os.Remove(p)
}

func probe(url string) int {
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func addrPort(addr, def string) string {
	if addr == "" {
		addr = def
	}
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[i:]
		}
	}
	return def
}
