package backup

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/internal/platform/sigs"
	"github.com/hikiuzrx/saga/pkg/json"
)

const chunkSize = 256 << 10

const gapPrefix = "wal gap: missing "

type View interface {
	Placement(owner string) Placement
	Online(owner string) bool
	CheckRevocation(chain []*x509.Certificate) error
}

type ServerConfig struct {
	Self    string
	Storage Storage
	Roots   *x509.CertPool
	View    View
	TmpDir  string
	Logger  *slog.Logger
}

type Server struct {
	backupv1.UnimplementedBackupServiceServer
	cfg ServerConfig
	log *slog.Logger

	mu      sync.Mutex
	rejects map[string]string
}

func NewServer(cfg ServerConfig) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &Server{cfg: cfg, log: cfg.Logger.With("component", "backup-server"), rejects: map[string]string{}}
}

func (s *Server) Rejections() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.rejects))
	for k, v := range s.rejects {
		out[k] = v
	}
	return out
}

func (s *Server) reject(owner string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		delete(s.rejects, owner)
		return
	}
	s.rejects[owner] = err.Error()
}

func callerNode(ctx context.Context) (string, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "no peer")
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.PeerCertificates) == 0 {
		return "", status.Error(codes.Unauthenticated, "no client certificate")
	}
	node, svc, err := mtls.PeerNodeID(info.State.PeerCertificates[0])
	if err != nil {
		return "", status.Error(codes.Unauthenticated, err.Error())
	}
	if svc != "backup" {
		return "", status.Errorf(codes.PermissionDenied, "%s/%s is not a backup identity", node, svc)
	}
	return node, nil
}

type chunkStream interface {
	Context() context.Context
	recv() (*backupv1.Chunk, error)
}

type walStream struct {
	backupv1.BackupService_PushWALServer
}

func (w walStream) recv() (*backupv1.Chunk, error) {
	r, err := w.Recv()
	return r.GetChunk(), err
}

type baseStream struct {
	backupv1.BackupService_PushBaseBackupServer
}

func (b baseStream) recv() (*backupv1.Chunk, error) {
	r, err := b.Recv()
	return r.GetChunk(), err
}

func (s *Server) PushWAL(stream backupv1.BackupService_PushWALServer) error {
	name, err := s.receive(walStream{stream}, KindWAL)
	if err != nil {
		return err
	}
	return stream.SendAndClose(&backupv1.PushWALResponse{Name: name})
}

func (s *Server) PushBaseBackup(stream backupv1.BackupService_PushBaseBackupServer) error {
	name, err := s.receive(baseStream{stream}, KindBase)
	if err != nil {
		return err
	}
	return stream.SendAndClose(&backupv1.PushBaseBackupResponse{Name: name})
}

func (s *Server) receive(stream chunkStream, kind Kind) (string, error) {
	caller, err := callerNode(stream.Context())
	if err != nil {
		return "", err
	}
	first, err := stream.recv()
	if err != nil {
		return "", err
	}
	owner, name := first.GetOwner(), first.GetName()
	if k, err := KindOf(name); err != nil || k != kind {
		return "", status.Errorf(codes.InvalidArgument, "%q is not a %s file", name, kind)
	}
	if caller != owner {
		return "", status.Errorf(codes.PermissionDenied, "only %s may push its backups, not %s", owner, caller)
	}
	if !slices.Contains(s.cfg.View.Placement(owner).Replicas, s.cfg.Self) {
		return "", status.Errorf(codes.PermissionDenied, "%s is not a replica of %s", s.cfg.Self, owner)
	}
	var sc sigs.Sidecar
	if err := json.Unmarshal(first.GetSidecar(), &sc); err != nil {
		return "", status.Errorf(codes.InvalidArgument, "sidecar: %v", err)
	}
	if sc.File != name {
		return "", status.Errorf(codes.InvalidArgument, "sidecar is for %q, not %q", sc.File, name)
	}
	if existing, err := s.cfg.Storage.Stat(owner, kind, name); err == nil && existing.Sidecar.CipherSHA256 == sc.CipherSHA256 {
		for {
			if _, err := stream.recv(); err != nil {
				break
			}
		}
		return name, nil
	}
	if kind == KindWAL {
		if err := s.checkContiguity(owner, name); err != nil {
			return "", err
		}
	}
	if q, ok := s.cfg.Storage.(*FS); ok && q.Quota > 0 {
		used, _ := q.Used(owner)
		if used+sc.Size > q.Quota {
			err := fmt.Errorf("%w: %s would use %d of %d bytes", ErrQuotaExceeded, owner, used+sc.Size, q.Quota)
			s.reject(owner, err)
			s.log.Warn("backup push rejected", "owner", owner, "file", name, "err", err)
			return "", status.Error(codes.ResourceExhausted, err.Error())
		}
	}
	tmp, err := os.CreateTemp(s.cfg.TmpDir, ".recv-*")
	if err != nil {
		return "", status.Error(codes.Internal, err.Error())
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	w := io.MultiWriter(tmp, h)
	var size int64
	for c := first; ; {
		n, err := w.Write(c.GetData())
		if err != nil {
			return "", status.Error(codes.Internal, err.Error())
		}
		size += int64(n)
		if size > sc.Size {
			return "", status.Errorf(codes.InvalidArgument, "%s is larger than its sidecar says", name)
		}
		c, err = stream.recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if size != sc.Size || digest != sc.CipherSHA256 {
		return "", status.Errorf(codes.DataLoss, "%s: received %d bytes with digest %s, sidecar says %d bytes %s", name, size, digest, sc.Size, sc.CipherSHA256)
	}
	if err := sigs.Verify(sc, digest, s.cfg.Roots, owner, s.cfg.View.CheckRevocation); err != nil {
		return "", status.Errorf(codes.PermissionDenied, "%s: %v", name, err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return "", status.Error(codes.Internal, err.Error())
	}
	if err := s.cfg.Storage.Put(owner, kind, name, tmp, size, sc); err != nil {
		if errors.Is(err, ErrQuotaExceeded) {
			s.reject(owner, err)
			return "", status.Error(codes.ResourceExhausted, err.Error())
		}
		return "", status.Error(codes.Internal, err.Error())
	}
	s.reject(owner, nil)
	return name, nil
}

func (s *Server) checkContiguity(owner, seg string) error {
	prev, ok := PrevSegment(seg)
	if !ok {
		return nil
	}
	if _, err := s.cfg.Storage.Stat(owner, KindWAL, prev); err == nil {
		return nil
	}
	stored, err := s.cfg.Storage.List(owner)
	if err != nil {
		return status.Error(codes.Internal, err.Error())
	}
	for _, f := range stored {
		if f.Kind == KindWAL && IsSegment(f.Name) && Timeline(f.Name) == Timeline(seg) && f.Name < seg {
			return status.Error(codes.FailedPrecondition, gapPrefix+prev)
		}
	}
	return nil
}

func GapFrom(err error) (string, bool) {
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.FailedPrecondition {
		return "", false
	}
	return strings.CutPrefix(st.Message(), gapPrefix)
}

func (s *Server) verify(owner string, f Stored) bool {
	r, sc, err := s.cfg.Storage.Get(owner, f.Kind, f.Name)
	if err != nil {
		return false
	}
	defer r.Close()
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return false
	}
	return sigs.Verify(sc, hex.EncodeToString(h.Sum(nil)), s.cfg.Roots, owner, nil) == nil
}

func (s *Server) mayRead(ctx context.Context, owner string) error {
	caller, err := callerNode(ctx)
	if err != nil {
		return err
	}
	if caller == owner || slices.Contains(s.cfg.View.Placement(owner).Replicas, caller) {
		return nil
	}
	return status.Errorf(codes.PermissionDenied, "%s is neither %s nor one of its current replicas", caller, owner)
}

func (s *Server) ListBackups(ctx context.Context, req *backupv1.ListBackupsRequest) (*backupv1.ListBackupsResponse, error) {
	if err := s.mayRead(ctx, req.GetOwner()); err != nil {
		return nil, err
	}
	files, err := s.cfg.Storage.List(req.GetOwner())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := &backupv1.ListBackupsResponse{}
	for _, f := range files {
		b, _ := json.Marshal(f.Sidecar)
		out.Entries = append(out.Entries, &backupv1.Entry{
			Kind: kindProto(f.Kind), Name: f.Name, Size: f.Size, Sidecar: b, Valid: s.verify(req.GetOwner(), f),
		})
	}
	out.UsedBytes, _ = s.cfg.Storage.Used(req.GetOwner())
	if q, ok := s.cfg.Storage.(*FS); ok {
		out.QuotaBytes = q.Quota
	}
	return out, nil
}

func (s *Server) Fetch(req *backupv1.FetchRequest, stream backupv1.BackupService_FetchServer) error {
	if err := s.mayRead(stream.Context(), req.GetOwner()); err != nil {
		return err
	}
	kind := kindFrom(req.GetKind())
	r, sc, err := s.cfg.Storage.Get(req.GetOwner(), kind, req.GetName())
	if errors.Is(err, ErrNotFound) {
		return status.Errorf(codes.NotFound, "%s/%s/%s", req.GetOwner(), kind, req.GetName())
	}
	if err != nil {
		return status.Error(codes.Internal, err.Error())
	}
	defer r.Close()
	b, _ := json.Marshal(sc)
	return sendChunks(r, &backupv1.Chunk{Owner: req.GetOwner(), Name: req.GetName(), Sidecar: b}, func(c *backupv1.Chunk) error {
		return stream.Send(&backupv1.FetchResponse{Chunk: c})
	})
}

func (s *Server) Delete(ctx context.Context, req *backupv1.DeleteRequest) (*backupv1.DeleteResponse, error) {
	caller, err := callerNode(ctx)
	if err != nil {
		return nil, err
	}
	if caller != req.GetOwner() {
		return nil, status.Errorf(codes.PermissionDenied, "only %s may delete its backups", req.GetOwner())
	}
	n := 0
	for _, f := range req.GetFiles() {
		if err := s.cfg.Storage.Delete(req.GetOwner(), kindFrom(f.GetKind()), f.GetName()); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		n++
	}
	s.log.Info("backups deleted by owner", "owner", req.GetOwner(), "files", n)
	return &backupv1.DeleteResponse{Deleted: int32(n)}, nil
}

func sendChunks(r io.Reader, head *backupv1.Chunk, send func(*backupv1.Chunk) error) error {
	buf := make([]byte, chunkSize)
	first := true
	for {
		n, err := io.ReadFull(r, buf)
		if n > 0 || first {
			c := &backupv1.Chunk{Data: append([]byte(nil), buf[:n]...)}
			if first {
				c.Owner, c.Name, c.Sidecar = head.GetOwner(), head.GetName(), head.GetSidecar()
				first = false
			}
			if serr := send(c); serr != nil {
				return serr
			}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func kindProto(k Kind) backupv1.Kind {
	if k == KindBase {
		return backupv1.Kind_KIND_BASE
	}
	return backupv1.Kind_KIND_WAL
}

func kindFrom(k backupv1.Kind) Kind {
	if k == backupv1.Kind_KIND_BASE {
		return KindBase
	}
	return KindWAL
}
