package backup

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	"github.com/hikiuzrx/saga/pkg/json"
)

type Dialer interface {
	Client(node string) (backupv1.BackupServiceClient, error)
}

type Report struct {
	Owner        string            `json:"owner"`
	Replicas     []string          `json:"replicas"`
	LatestBase   string            `json:"latest_base"`
	LatestBaseAt time.Time         `json:"latest_base_at"`
	SafeWAL      map[string]string `json:"safe_wal"`
}

type AgentConfig struct {
	Self        string
	Queue       Queue
	Storage     Storage
	Protector   Protector
	Roots       *x509.CertPool
	Members     *Members
	Dial        Dialer
	Server      *Server
	Logger      *slog.Logger
	Now         func() time.Time
	Tick        time.Duration
	MaxBackoff  time.Duration
	ReportEvery time.Duration
	Report      func(ctx context.Context, r Report) error
}

type Agent struct {
	cfg  AgentConfig
	log  *slog.Logger
	acks *ackState
	kick chan struct{}

	mu         sync.Mutex
	workers    map[string]*worker
	lastReport Report
	reportedAt time.Time
	errs       map[string]string
}

func NewAgent(cfg AgentConfig) (*Agent, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Tick <= 0 {
		cfg.Tick = 2 * time.Second
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = 30 * time.Second
	}
	if cfg.ReportEvery <= 0 {
		cfg.ReportEvery = 30 * time.Second
	}
	if err := cfg.Queue.Init(); err != nil {
		return nil, err
	}
	acks, err := loadAcks(filepath.Join(cfg.Queue.Root, "state", "acks.json"))
	if err != nil {
		return nil, err
	}
	return &Agent{
		cfg: cfg, log: cfg.Logger.With("component", "backup-agent"), acks: acks, kick: make(chan struct{}, 1),
		workers: map[string]*worker{}, errs: map[string]string{},
	}, nil
}

func (a *Agent) Kick() {
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *Agent) Run(ctx context.Context) {
	t := time.NewTicker(a.cfg.Tick)
	defer t.Stop()
	for {
		if err := a.Step(ctx); err != nil && ctx.Err() == nil {
			a.log.Warn("backup step incomplete", "err", err)
		}
		select {
		case <-ctx.Done():
			a.stopWorkers()
			return
		case <-a.kick:
		case <-t.C:
		}
	}
}

func (a *Agent) Step(ctx context.Context) error {
	var errs []error
	if n, err := a.cfg.Queue.ProtectPending(a.cfg.Protector); err != nil {
		errs = append(errs, err)
	} else if n > 0 {
		a.log.Debug("files encrypted and signed", "count", n)
	}
	files, err := a.cfg.Queue.Ready()
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	place := a.cfg.Members.Placement(a.cfg.Self)
	a.syncWorkers(ctx, place.Replicas)
	errs = append(errs, a.retention(ctx, files), a.dropOldReplicas(ctx, place), a.rereplicate(ctx), a.report(ctx, files, place))
	return errors.Join(errs...)
}

func (a *Agent) setErr(key string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err == nil {
		delete(a.errs, key)
		return
	}
	a.errs[key] = err.Error()
}

type worker struct {
	replica string
	cancel  context.CancelFunc
	kick    chan struct{}
	done    chan struct{}
}

func (a *Agent) syncWorkers(ctx context.Context, replicas []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for r, w := range a.workers {
		if !slices.Contains(replicas, r) {
			w.cancel()
			delete(a.workers, r)
		}
	}
	for _, r := range replicas {
		w, ok := a.workers[r]
		if !ok {
			wctx, cancel := context.WithCancel(ctx)
			w = &worker{replica: r, cancel: cancel, kick: make(chan struct{}, 1), done: make(chan struct{})}
			a.workers[r] = w
			go a.runWorker(wctx, w)
			a.log.Info("backup replica assigned", "replica", r)
		}
		select {
		case w.kick <- struct{}{}:
		default:
		}
	}
}

func (a *Agent) stopWorkers() {
	a.mu.Lock()
	ws := make([]*worker, 0, len(a.workers))
	for _, w := range a.workers {
		w.cancel()
		ws = append(ws, w)
	}
	a.workers = map[string]*worker{}
	a.mu.Unlock()
	for _, w := range ws {
		<-w.done
	}
}

func (a *Agent) runWorker(ctx context.Context, w *worker) {
	defer close(w.done)
	wait := time.Second
	synced := false
	for ctx.Err() == nil {
		err := a.pushPending(ctx, w.replica, &synced)
		a.setErr("replica "+w.replica, err)
		delay := a.cfg.Tick
		if err != nil {
			if ctx.Err() == nil {
				a.log.Debug("push to replica failed", "replica", w.replica, "err", err, "retry_in", wait)
			}
			delay, wait = wait, min(wait*2, a.cfg.MaxBackoff)
		} else {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
		case <-w.kick:
			if err != nil {
				select {
				case <-ctx.Done():
				case <-time.After(delay):
				}
			}
		case <-time.After(delay):
		}
	}
}

func (a *Agent) want(replica string, files []ReadyFile) []ReadyFile {
	if a.acks.any(replica) {
		return files
	}
	latest := ""
	for _, f := range files {
		if f.Kind == KindBase {
			latest = f.Name
		}
	}
	if latest == "" {
		return files
	}
	var out []ReadyFile
	for _, f := range files {
		if sortKey(f.Name) >= sortKey(latest) {
			out = append(out, f)
		}
	}
	return out
}

func (a *Agent) pushPending(ctx context.Context, replica string, synced *bool) error {
	client, err := a.cfg.Dial.Client(replica)
	if err != nil {
		return err
	}
	if !*synced {
		lctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		resp, err := client.ListBackups(lctx, &backupv1.ListBackupsRequest{Owner: a.cfg.Self})
		cancel()
		if err != nil {
			return fmt.Errorf("list on %s: %w", replica, err)
		}
		for _, e := range resp.GetEntries() {
			if e.GetValid() {
				a.acks.set(e.GetName(), replica, true)
			}
		}
		*synced = true
	}
	files, err := a.cfg.Queue.Ready()
	if err != nil {
		return err
	}
	for _, f := range a.want(replica, files) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if a.acks.has(f.Name, replica) {
			continue
		}
		cipher, sidecar := a.cfg.Queue.ReadyPaths(f.Name)
		err := a.push(ctx, client, a.cfg.Self, f.Kind, f.Name, cipher, sidecar)
		if gap, ok := GapFrom(err); ok {
			a.log.Warn("replica reports a wal gap, re-pushing from it", "replica", replica, "from", gap)
			a.acks.unackFrom(replica, gap)
			return a.pushPending(ctx, replica, synced)
		}
		if err != nil {
			return fmt.Errorf("push %s to %s: %w", f.Name, replica, err)
		}
		a.acks.set(f.Name, replica, true)
		if err := a.acks.save(); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) push(ctx context.Context, client backupv1.BackupServiceClient, owner string, kind Kind, name, cipher, sidecarPath string) error {
	sc, err := os.ReadFile(sidecarPath)
	if err != nil {
		return err
	}
	f, err := os.Open(cipher)
	if err != nil {
		return err
	}
	defer f.Close()
	return pushReader(ctx, client, owner, kind, name, f, sc)
}

func pushReader(ctx context.Context, client backupv1.BackupServiceClient, owner string, kind Kind, name string, r io.Reader, sidecar []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	head := &backupv1.Chunk{Owner: owner, Name: name, Sidecar: sidecar}
	if kind == KindWAL {
		s, err := client.PushWAL(ctx)
		if err != nil {
			return err
		}
		if err := sendChunks(r, head, func(c *backupv1.Chunk) error { return s.Send(&backupv1.PushWALRequest{Chunk: c}) }); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		_, err = s.CloseAndRecv()
		return err
	}
	s, err := client.PushBaseBackup(ctx)
	if err != nil {
		return err
	}
	if err := sendChunks(r, head, func(c *backupv1.Chunk) error { return s.Send(&backupv1.PushBaseBackupRequest{Chunk: c}) }); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	_, err = s.CloseAndRecv()
	return err
}

func (a *Agent) retention(ctx context.Context, files []ReadyFile) error {
	keep := a.cfg.Members.Settings().KeepBase
	var bases []string
	for _, f := range files {
		if f.Kind == KindBase {
			bases = append(bases, f.Name)
		}
	}
	if len(bases) <= keep {
		return nil
	}
	floor := BaseStart(bases[len(bases)-keep])
	kept := map[string]bool{}
	for _, b := range bases[len(bases)-keep:] {
		kept[b] = true
	}
	var old []ReadyFile
	for _, f := range files {
		if (f.Kind == KindBase && !kept[f.Name]) || (f.Kind == KindWAL && f.Name < floor) {
			old = append(old, f)
		}
	}
	w := a.cfg.Members.Settings().W
	byReplica := map[string][]*backupv1.FileRef{}
	var removable []string
	for _, f := range old {
		holders := a.acks.holders(f.Name)
		if len(holders) < w {
			continue
		}
		for _, r := range holders {
			byReplica[r] = append(byReplica[r], &backupv1.FileRef{Kind: kindProto(f.Kind), Name: f.Name})
		}
		removable = append(removable, f.Name)
	}
	var errs []error
	failed := map[string]bool{}
	for r, refs := range byReplica {
		if err := a.deleteOn(ctx, r, refs); err != nil {
			errs = append(errs, err)
			failed[r] = true
		}
	}
	for _, name := range removable {
		holders := a.acks.holders(name)
		if slices.ContainsFunc(holders, func(r string) bool { return failed[r] }) {
			continue
		}
		if err := a.cfg.Queue.RemoveReady(name); err != nil {
			errs = append(errs, err)
			continue
		}
		a.acks.forget(name)
	}
	if len(removable) > 0 {
		a.log.Info("retention applied", "removed", len(removable), "keep_base", keep)
	}
	errs = append(errs, a.acks.save())
	return errors.Join(errs...)
}

func (a *Agent) deleteOn(ctx context.Context, replica string, refs []*backupv1.FileRef) error {
	client, err := a.cfg.Dial.Client(replica)
	if err != nil {
		return err
	}
	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err = client.Delete(dctx, &backupv1.DeleteRequest{Owner: a.cfg.Self, Files: refs})
	return err
}

func (a *Agent) dropOldReplicas(ctx context.Context, place Placement) error {
	need := min(place.RF, len(place.Replicas))
	var errs []error
	for _, old := range a.acks.replicas() {
		if slices.Contains(place.Replicas, old) {
			continue
		}
		held := a.acks.heldBy(old)
		var covered []string
		for _, name := range held {
			current := 0
			for _, h := range a.acks.holders(name) {
				if slices.Contains(place.Replicas, h) {
					current++
				}
			}
			if current >= need {
				covered = append(covered, name)
			}
		}
		if len(covered) == 0 {
			continue
		}
		refs := make([]*backupv1.FileRef, 0, len(covered))
		for _, name := range covered {
			k, _ := KindOf(name)
			refs = append(refs, &backupv1.FileRef{Kind: kindProto(k), Name: name})
		}
		if err := a.deleteOn(ctx, old, refs); err != nil {
			errs = append(errs, fmt.Errorf("release old replica %s: %w", old, err))
			continue
		}
		for _, name := range covered {
			a.acks.set(name, old, false)
		}
		a.log.Info("old backup replica released the files its successors confirmed", "replica", old, "released", len(covered), "kept_until_retention", len(held)-len(covered))
	}
	errs = append(errs, a.acks.save())
	return errors.Join(errs...)
}

func (a *Agent) rereplicate(ctx context.Context) error {
	owners, err := a.cfg.Storage.Owners()
	if err != nil {
		return err
	}
	var errs []error
	for _, owner := range owners {
		if owner == a.cfg.Self || a.cfg.Members.Online(owner) {
			continue
		}
		if err := a.rereplicateOwner(ctx, owner); err != nil {
			errs = append(errs, fmt.Errorf("re-replicate %s: %w", owner, err))
		}
	}
	return errors.Join(errs...)
}

func (a *Agent) rereplicateOwner(ctx context.Context, owner string) error {
	place := a.cfg.Members.Placement(owner)
	if !slices.Contains(place.Replicas, a.cfg.Self) {
		return nil
	}
	have := map[string]bool{}
	if stored, err := a.cfg.Storage.List(owner); err == nil {
		for _, f := range stored {
			have[f.Name] = true
		}
	}
	var errs []error
	for _, c := range a.cfg.Members.Candidates() {
		if c.NodeID == a.cfg.Self || c.NodeID == owner {
			continue
		}
		client, err := a.cfg.Dial.Client(c.NodeID)
		if err != nil {
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		resp, err := client.ListBackups(lctx, &backupv1.ListBackupsRequest{Owner: owner})
		cancel()
		if err != nil {
			continue
		}
		files := make([]ReadyFile, 0, len(resp.GetEntries()))
		for _, e := range resp.GetEntries() {
			if e.GetValid() {
				files = append(files, ReadyFile{Name: e.GetName(), Kind: kindFrom(e.GetKind()), Size: e.GetSize()})
			}
		}
		SortFiles(files)
		latest := ""
		for _, f := range files {
			if f.Kind == KindBase {
				latest = f.Name
			}
		}
		for _, f := range files {
			if have[f.Name] || (latest != "" && sortKey(f.Name) < sortKey(latest)) {
				continue
			}
			if err := a.pull(ctx, client, owner, f); err != nil {
				errs = append(errs, fmt.Errorf("pull %s/%s from %s: %w", owner, f.Name, c.NodeID, err))
				break
			}
			have[f.Name] = true
			a.log.Info("backup pulled from a surviving holder", "owner", owner, "holder", c.NodeID, "file", f.Name)
		}
	}
	return errors.Join(errs...)
}

func (a *Agent) pull(ctx context.Context, client backupv1.BackupServiceClient, owner string, f ReadyFile) error {
	tmp, err := os.CreateTemp(a.cfg.Queue.Peers(), ".pull-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	sc, err := FetchTo(ctx, client, owner, f.Kind, f.Name, tmp, a.cfg.Roots)
	if err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return a.cfg.Storage.Put(owner, f.Kind, f.Name, tmp, sc.Size, sc)
}

func (a *Agent) listValid(ctx context.Context, replica, owner string) (map[string]bool, error) {
	client, err := a.cfg.Dial.Client(replica)
	if err != nil {
		return nil, err
	}
	lctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := client.ListBackups(lctx, &backupv1.ListBackupsRequest{Owner: owner})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, e := range resp.GetEntries() {
		if e.GetValid() {
			out[e.GetName()] = true
		}
	}
	return out, nil
}

func (a *Agent) report(ctx context.Context, files []ReadyFile, place Placement) error {
	if a.cfg.Report == nil || len(place.Replicas) == 0 {
		return nil
	}
	r := Report{Owner: a.cfg.Self, Replicas: place.Replicas, SafeWAL: map[string]string{}}
	for _, f := range files {
		if f.Kind == KindBase {
			r.LatestBase, r.LatestBaseAt = f.Name, f.ModTime.UTC()
		}
	}
	for _, rep := range place.Replicas {
		for _, name := range a.acks.heldBy(rep) {
			if k, _ := KindOf(name); k == KindWAL && name > r.SafeWAL[rep] {
				r.SafeWAL[rep] = name
			}
		}
	}
	a.mu.Lock()
	same := equalReport(r, a.lastReport)
	due := a.cfg.Now().Sub(a.reportedAt) >= a.cfg.ReportEvery
	a.mu.Unlock()
	if same || !due {
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := a.cfg.Report(rctx, r); err != nil {
		return fmt.Errorf("report to pd: %w", err)
	}
	a.mu.Lock()
	a.lastReport, a.reportedAt = r, a.cfg.Now()
	a.mu.Unlock()
	return nil
}

func equalReport(x, y Report) bool {
	bx, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return string(bx) == string(by)
}

type ReplicaHealth struct {
	Lag       int    `json:"lag"`
	LastError string `json:"last_error,omitempty"`
}

type Health struct {
	QueueSize        int                      `json:"queue_size"`
	OldestUnsafeAge  float64                  `json:"oldest_unsafe_age_seconds"`
	LastBaseBackupAt *time.Time               `json:"last_base_backup_at"`
	Replicas         map[string]ReplicaHealth `json:"replicas"`
	RF               int                      `json:"rf"`
	W                int                      `json:"write_quorum"`
	UnderReplicated  bool                     `json:"under_replicated"`
	Rejections       map[string]string        `json:"rejections,omitempty"`
	Errors           map[string]string        `json:"errors,omitempty"`
}

func (a *Agent) Health() Health {
	files, _ := a.cfg.Queue.Ready()
	pending, _ := a.cfg.Queue.Pending()
	place := a.cfg.Members.Placement(a.cfg.Self)
	w := a.cfg.Members.Settings().W
	h := Health{QueueSize: pending, Replicas: map[string]ReplicaHealth{}, RF: place.RF, W: w, UnderReplicated: place.UnderReplicated}
	now := a.cfg.Now()
	for _, f := range files {
		if f.Kind == KindBase {
			t := f.ModTime.UTC()
			h.LastBaseBackupAt = &t
		}
		if len(a.acks.holders(f.Name)) < w {
			h.QueueSize++
			if age := now.Sub(f.ModTime).Seconds(); age > h.OldestUnsafeAge {
				h.OldestUnsafeAge = age
			}
		}
	}
	a.mu.Lock()
	errs := make(map[string]string, len(a.errs))
	for k, v := range a.errs {
		errs[k] = v
	}
	a.mu.Unlock()
	for _, r := range place.Replicas {
		lag := 0
		for _, f := range a.want(r, files) {
			if !a.acks.has(f.Name, r) {
				lag++
			}
		}
		h.Replicas[r] = ReplicaHealth{Lag: lag, LastError: errs["replica "+r]}
		delete(errs, "replica "+r)
	}
	if len(errs) > 0 {
		h.Errors = errs
	}
	if a.cfg.Server != nil {
		if rj := a.cfg.Server.Rejections(); len(rj) > 0 {
			h.Rejections = rj
		}
	}
	return h
}

type ackState struct {
	path string
	mu   sync.Mutex
	m    map[string]map[string]bool
}

func loadAcks(path string) (*ackState, error) {
	s := &ackState{path: path, m: map[string]map[string]bool{}}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	raw := map[string][]string{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for name, rs := range raw {
		s.m[name] = map[string]bool{}
		for _, r := range rs {
			s.m[name][r] = true
		}
	}
	return s, nil
}

func (s *ackState) save() error {
	s.mu.Lock()
	raw := make(map[string][]string, len(s.m))
	for name, rs := range s.m {
		for r := range rs {
			raw[name] = append(raw[name], r)
		}
		sort.Strings(raw[name])
	}
	s.mu.Unlock()
	b, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return writeFileSync(s.path, b)
}

func (s *ackState) set(name, replica string, v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m[name] == nil {
		s.m[name] = map[string]bool{}
	}
	if v {
		s.m[name][replica] = true
	} else {
		delete(s.m[name], replica)
	}
}

func (s *ackState) has(name, replica string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[name][replica]
}

func (s *ackState) any(replica string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rs := range s.m {
		if rs[replica] {
			return true
		}
	}
	return false
}

func (s *ackState) holders(name string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for r := range s.m[name] {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func (s *ackState) heldBy(replica string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for name, rs := range s.m {
		if rs[replica] {
			out = append(out, name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return sortKey(out[i]) < sortKey(out[j]) })
	return out
}

func (s *ackState) replicas() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	for _, rs := range s.m {
		for r := range rs {
			seen[r] = true
		}
	}
	out := make([]string, 0, len(seen))
	for r := range seen {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func (s *ackState) unackFrom(replica, from string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, rs := range s.m {
		if !strings.HasPrefix(name, "base-") && name >= from {
			delete(rs, replica)
		}
	}
}

func (s *ackState) dropReplica(replica string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rs := range s.m {
		delete(rs, replica)
	}
}

func (s *ackState) forget(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, name)
}
