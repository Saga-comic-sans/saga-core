package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.etcd.io/raft/v3/raftpb"

	"github.com/hikiuzrx/saga/internal/pd/api"
	"github.com/hikiuzrx/saga/internal/pd/fsm"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/pkg/json"
)

const adminTimeout = 15 * time.Second

var errVoterCount = errors.New("voters must stay at 3 or 5 (1 only for a fresh bootstrap)")

func (s *Server) adminServer() (*http.Server, error) {
	f := s.cfg.TLS
	tlsCfg, err := mtls.ServerConfig(f.Cert, f.Key, f.Root, mtls.WithChainCheck(mtls.RequireAdmin()), mtls.WithRevocation(Revocations{FSM: s.fsm}))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /members/{id}/promote", s.admin(s.promote))
	mux.HandleFunc("POST /members/{id}/demote", s.admin(s.demote))
	mux.HandleFunc("POST /members/{id}/revoke", s.admin(s.revoke))
	mux.HandleFunc("POST /members/{id}/revoke-intermediate", s.admin(s.revokeIntermediate))
	mux.HandleFunc("POST /members/{id}/decommission", s.admin(s.decommission))
	mux.HandleFunc("PUT /config/{id}", s.admin(s.setBackupConfig))
	return &http.Server{
		Handler: mux, TLSConfig: tlsCfg, ReadHeaderTimeout: 5 * time.Second,
		ErrorLog: slog.NewLogLogger(s.log.Handler(), slog.LevelDebug),
	}, nil
}

type adminError struct {
	code int
	msg  string
}

func (e *adminError) Error() string { return e.msg }

func fail(code int, format string, a ...any) error {
	return &adminError{code: code, msg: fmt.Sprintf(format, a...)}
}

func (s *Server) admin(fn func(ctx context.Context, r *http.Request, id string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var name string
		if r.TLS != nil && len(r.TLS.VerifiedChains) > 0 {
			name, _ = mtls.PeerAdmin(r.TLS.VerifiedChains[0])
		}
		if name == "" {
			json.Error(w, http.StatusForbidden, "admin certificate required")
			return
		}
		id := r.PathValue("id")
		if s.Node() == nil {
			json.Error(w, http.StatusServiceUnavailable, "pd is starting")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), adminTimeout)
		defer cancel()
		_, err := s.Node().LinearizableRead(ctx)
		if err == nil {
			err = fn(ctx, r, id)
		}
		var ae *adminError
		switch {
		case err == nil:
			s.log.Info("admin action", "admin", name, "path", r.URL.Path)
			ms, idx := s.fsm.Members()
			now := s.cfg.Now()
			out := make([]any, 0, len(ms))
			for _, m := range ms {
				out = append(out, api.MemberProto(m, now))
			}
			json.Write(w, http.StatusOK, map[string]any{"members": out, "applied_index": idx})
		case errors.As(err, &ae):
			json.Error(w, ae.code, ae.msg)
		default:
			json.Error(w, http.StatusServiceUnavailable, err.Error())
		}
	}
}

func (s *Server) approved(id string) (fsm.Member, error) {
	m, ok := s.fsm.Member(id)
	if !ok {
		return m, fail(http.StatusNotFound, "%s is not a member", id)
	}
	if m.Status != fsm.StatusApproved {
		return m, fail(http.StatusConflict, "%s is %s", id, m.Status)
	}
	return m, nil
}

func (s *Server) targets(r *http.Request, id string) ([]fsm.Member, error) {
	ids := []string{id}
	if with := r.URL.Query().Get("with"); with != "" {
		ids = append(ids, strings.Split(with, ",")...)
	}
	var out []fsm.Member
	for _, x := range ids {
		m, err := s.approved(strings.TrimSpace(x))
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func validVoters(n int) bool { return n == 3 || n == 5 }

func (s *Server) promote(ctx context.Context, r *http.Request, id string) error {
	ms, err := s.targets(r, id)
	if err != nil {
		return err
	}
	voters, _ := s.Node().ConfState()
	var changes []*raftpb.ConfChangeSingle
	for _, m := range ms {
		if contains(voters, m.RaftID) {
			return fail(http.StatusConflict, "%s is already a voter", m.NodeID)
		}
		changes = append(changes, change(raftpb.ConfChangeType_ConfChangeAddNode, m.RaftID))
	}
	if !validVoters(len(voters) + len(changes)) {
		return fail(http.StatusConflict, "%s: %d voters would become %d", errVoterCount, len(voters), len(voters)+len(changes))
	}
	return s.Node().ProposeConfChange(ctx, changes, nil)
}

func (s *Server) demote(ctx context.Context, r *http.Request, id string) error {
	ms, err := s.targets(r, id)
	if err != nil {
		return err
	}
	voters, _ := s.Node().ConfState()
	var changes []*raftpb.ConfChangeSingle
	for _, m := range ms {
		if !contains(voters, m.RaftID) {
			return fail(http.StatusConflict, "%s is not a voter", m.NodeID)
		}
		changes = append(changes, change(raftpb.ConfChangeType_ConfChangeAddLearnerNode, m.RaftID))
	}
	if !validVoters(len(voters) - len(changes)) {
		return fail(http.StatusConflict, "%s: %d voters would become %d", errVoterCount, len(voters), len(voters)-len(changes))
	}
	return s.Node().ProposeConfChange(ctx, changes, nil)
}

func (s *Server) revoke(ctx context.Context, _ *http.Request, id string) error {
	if _, ok := s.fsm.Member(id); !ok {
		return fail(http.StatusNotFound, "%s is not a member", id)
	}
	cmd, err := fsm.NewCommand(fsm.TypeRevoke, fsm.Revoke{NodeID: id})
	if err != nil {
		return fail(http.StatusBadRequest, "%v", err)
	}
	_, err = s.Node().Propose(ctx, cmd)
	return err
}

func (s *Server) revokeIntermediate(ctx context.Context, _ *http.Request, id string) error {
	if _, err := s.approved(id); err != nil {
		return err
	}
	cmd, err := fsm.NewCommand(fsm.TypeRevokeCA, fsm.Revoke{NodeID: id})
	if err != nil {
		return fail(http.StatusBadRequest, "%v", err)
	}
	_, err = s.Node().Propose(ctx, cmd)
	return err
}

func (s *Server) decommission(ctx context.Context, r *http.Request, id string) error {
	var body struct {
		NewOwner string `json:"new_owner"`
	}
	if err := json.Decode(nil, r, &body); err != nil || body.NewOwner == "" {
		return fail(http.StatusBadRequest, `body must be {"new_owner": "<node>"}`)
	}
	m, err := s.approved(id)
	if err != nil {
		return err
	}
	if _, err := s.approved(body.NewOwner); err != nil || body.NewOwner == id {
		return fail(http.StatusConflict, "new owner %s must be another approved member", body.NewOwner)
	}
	n := s.Node()
	voters, learners := n.ConfState()
	changes := []*raftpb.ConfChangeSingle{change(raftpb.ConfChangeType_ConfChangeRemoveNode, m.RaftID)}
	if contains(voters, m.RaftID) {
		next, ok := s.pickLearner(learners, m.NodeID)
		if !ok {
			return fail(http.StatusConflict, "%s is a voter and no live learner can replace it: add a node first", id)
		}
		changes = append(changes, change(raftpb.ConfChangeType_ConfChangeAddNode, next.RaftID))
	}
	cmd, err := fsm.NewCommand(fsm.TypeDecommission, fsm.Decommission{NodeID: id, NewOwner: body.NewOwner})
	if err != nil {
		return fail(http.StatusBadRequest, "%v", err)
	}
	if _, err := n.Propose(ctx, cmd); err != nil {
		return err
	}
	return n.ProposeConfChange(ctx, changes, nil)
}

func (s *Server) setBackupConfig(ctx context.Context, r *http.Request, key string) error {
	if !strings.HasPrefix(key, "backup.") {
		return fail(http.StatusBadRequest, "only backup.* settings can be changed here")
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := json.Decode(nil, r, &body); err != nil {
		return fail(http.StatusBadRequest, `body must be {"value": "<value>"}`)
	}
	if err := validBackupSetting(key, body.Value); err != nil {
		return fail(http.StatusBadRequest, "%s: %v", key, err)
	}
	cmd, err := fsm.NewSetConfig(key, body.Value)
	if err != nil {
		return fail(http.StatusBadRequest, "%v", err)
	}
	_, err = s.Node().Propose(ctx, cmd)
	return err
}

func validBackupSetting(key, v string) error {
	switch {
	case key == "backup.default_rf", key == "backup.write_quorum", key == "backup.keep_base", strings.HasPrefix(key, "backup.rf."):
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return errors.New("want a positive integer")
		}
	case key == "backup.down_grace":
		if d, err := time.ParseDuration(v); err != nil || d < 0 {
			return errors.New("want a duration such as 24h")
		}
	case key == "backup.diverse":
		if _, err := strconv.ParseBool(v); err != nil {
			return errors.New("want true or false")
		}
	default:
		return errors.New("unknown backup setting")
	}
	return nil
}

func (s *Server) pickLearner(learners []uint64, exclude string) (fsm.Member, bool) {
	ms, _ := s.fsm.Members()
	sort.Slice(ms, func(i, j int) bool { return ms[i].NodeID < ms[j].NodeID })
	now := s.cfg.Now()
	for _, m := range ms {
		if m.NodeID != exclude && m.Status == fsm.StatusApproved && contains(learners, m.RaftID) && !api.IsDown(m, now) {
			return m, true
		}
	}
	return fsm.Member{}, false
}

func change(t raftpb.ConfChangeType, id uint64) *raftpb.ConfChangeSingle {
	return &raftpb.ConfChangeSingle{Type: t.Enum(), NodeId: &id}
}
