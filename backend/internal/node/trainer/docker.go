// Package trainer runs federated-learning trainer jobs in throwaway Docker
// containers through the Docker Engine HTTP API (docs/federated-learning.md
// section 8.2). It uses only the standard library: in the compose stack the
// node talks to a socket proxy that allows container operations only.
package trainer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain/federated"
)

// APIVersion is the pinned Docker Engine API version. 1.44 is the oldest
// version Docker Engine 29 accepts by default and still served by newer ones.
const APIVersion = "v1.44"

const (
	defaultTimeout  = 5 * time.Minute
	defaultMemory   = 1 << 30
	defaultNanoCPUs = 2_000_000_000

	containerUser  = "65532:65532" // distroless nonroot, same as the node
	jobsMount      = "/jobs"
	logTailLines   = 200
	maxLogBytes    = 1 << 20
	maxErrBytes    = 64 << 10
	cleanupTimeout = 30 * time.Second

	labelJob  = "saga.fl.job"
	labelNode = "saga.node"
)

// Config locates Docker and shapes the trainer container.
type Config struct {
	Host        string        // tcp://host:2375, http://host:port or unix:///var/run/docker.sock; empty = no trainer
	Image       string        // trainer image, built locally
	Volume      string        // named volume mounted at /jobs in the trainer; empty = bind-mount JobsDir
	JobsDir     string        // where this process sees the same volume
	Node        string        // this node's id, used as a container label
	Timeout     time.Duration // per job, default 5m
	MemoryBytes int64         // default 1 GiB
	NanoCPUs    int64         // default 2 CPUs
}

// Docker is a federated.Trainer backed by the Docker Engine API.
type Docker struct {
	cfg  Config
	log  *slog.Logger
	http *http.Client
	base string // scheme://host/<APIVersion>
	off  error  // set when no trainer can run; returned by every call
	sem  chan struct{}

	// cmd builds the container command; tests swap it for a stand-in image.
	cmd func(jobID string) []string
}

var _ federated.Trainer = (*Docker)(nil)

// New builds a runner. It never fails: a missing or malformed Host makes every
// call return federated.ErrTrainerUnavailable.
func New(cfg Config, logger *slog.Logger) *Docker {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.MemoryBytes <= 0 {
		cfg.MemoryBytes = defaultMemory
	}
	if cfg.NanoCPUs <= 0 {
		cfg.NanoCPUs = defaultNanoCPUs
	}
	if cfg.Volume == "" && cfg.JobsDir != "" {
		// bind mount: Docker wants an absolute path
		if abs, err := filepath.Abs(cfg.JobsDir); err == nil {
			cfg.JobsDir = abs
		}
	}
	d := &Docker{cfg: cfg, log: logger.With("component", "fl-trainer"), sem: make(chan struct{}, 1), cmd: trainerCmd}
	base, transport, err := endpoint(cfg.Host)
	switch {
	case cfg.Host == "":
		d.off = fmt.Errorf("%w: no Docker host configured", federated.ErrTrainerUnavailable)
	case err != nil:
		d.off = fmt.Errorf("%w: %w", federated.ErrTrainerUnavailable, err)
		d.log.Error("trainer disabled", "err", err)
	case cfg.JobsDir == "" || cfg.Image == "":
		d.off = fmt.Errorf("%w: jobs folder and trainer image are required", federated.ErrTrainerUnavailable)
		d.log.Error("trainer disabled", "err", d.off)
	default:
		d.base = base + "/" + APIVersion
		d.http = &http.Client{Transport: transport}
	}
	return d
}

func trainerCmd(jobID string) []string {
	return []string{"python", "-m", "saga_trainer", jobsMount + "/" + jobID + "/job.json"}
}

func endpoint(host string) (string, *http.Transport, error) {
	if host == "" {
		return "", nil, nil
	}
	u, err := url.Parse(host)
	if err != nil {
		return "", nil, fmt.Errorf("docker host %q: %w", host, err)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		Proxy:               nil,
		DialContext:         dialer.DialContext,
		MaxIdleConns:        4,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	switch u.Scheme {
	case "tcp", "http":
		if u.Host == "" {
			return "", nil, fmt.Errorf("docker host %q: missing host", host)
		}
		return "http://" + u.Host, t, nil
	case "unix":
		if u.Path == "" {
			return "", nil, fmt.Errorf("docker host %q: missing socket path", host)
		}
		sock := u.Path
		t.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", sock)
		}
		return "http://docker", t, nil
	default:
		return "", nil, fmt.Errorf("docker host %q: scheme must be tcp, http or unix", host)
	}
}

// Run runs one job, waiting for the previous one to finish first.
func (d *Docker) Run(ctx context.Context, job federated.Job) (federated.Result, error) {
	if d.off != nil {
		return federated.Result{}, d.off
	}
	if err := d.acquire(ctx); err != nil {
		return federated.Result{}, err
	}
	defer d.release()

	id := job.ID.String()
	start := time.Now()
	dir, err := writeJob(d.cfg.JobsDir, job)
	if err != nil {
		return federated.Result{}, err
	}
	defer func() {
		if err := removeJob(d.cfg.JobsDir, id); err != nil {
			d.log.Warn("remove job folder", "job", id, "err", err)
		}
	}()

	res, err := d.runContainer(ctx, id)
	if err != nil {
		return res, err
	}
	if res.Output, err = readResult(dir); err != nil {
		return res, fmt.Errorf("trainer job %s: %w", id, err)
	}
	d.log.Info("trainer job finished", "job", id, "command", job.Command, "exit_code", res.ExitCode,
		"result", res.Output != nil, "duration", time.Since(start).Round(time.Millisecond))
	return res, nil
}

// runContainer creates, starts and waits for the trainer container, reads its
// log tail and always removes it.
func (d *Docker) runContainer(ctx context.Context, id string) (federated.Result, error) {
	cid, err := d.create(ctx, id)
	if err != nil {
		return federated.Result{}, err
	}
	defer d.remove(ctx, cid)

	if _, err := d.call(ctx, http.MethodPost, "/containers/"+cid+"/start", nil, nil, nil); err != nil {
		return federated.Result{}, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
	defer cancel()
	var waited struct {
		StatusCode int
		Error      *struct{ Message string }
	}
	_, err = d.call(waitCtx, http.MethodPost, "/containers/"+cid+"/wait", nil, nil, &waited)
	if err != nil {
		if ctx.Err() != nil || waitCtx.Err() == nil {
			return federated.Result{}, err
		}
		cctx, ccancel := d.cleanupCtx(ctx)
		defer ccancel()
		if _, kerr := d.call(cctx, http.MethodPost, "/containers/"+cid+"/kill", nil, nil, nil); kerr != nil {
			d.log.Warn("kill timed-out trainer", "job", id, "err", kerr)
		}
		tail := d.logTail(cctx, cid)
		return federated.Result{LogTail: tail}, fmt.Errorf("%w: job %s ran past %s", federated.ErrTrainerTimeout, id, d.cfg.Timeout)
	}
	if waited.Error != nil && waited.Error.Message != "" {
		return federated.Result{}, fmt.Errorf("trainer job %s: docker wait: %s", id, waited.Error.Message)
	}
	return federated.Result{ExitCode: waited.StatusCode, LogTail: d.logTail(ctx, cid)}, nil
}

type mount struct {
	Type   string
	Source string
	Target string
}

type hostConfig struct {
	Mounts         []mount
	NetworkMode    string
	ReadonlyRootfs bool
	Tmpfs          map[string]string
	Memory         int64
	NanoCpus       int64
	CapDrop        []string
	SecurityOpt    []string
	AutoRemove     bool
}

type createRequest struct {
	Image      string
	Cmd        []string
	User       string
	Labels     map[string]string
	HostConfig hostConfig
}

func (d *Docker) create(ctx context.Context, id string) (string, error) {
	m := mount{Type: "volume", Source: d.cfg.Volume, Target: jobsMount}
	if d.cfg.Volume == "" {
		m = mount{Type: "bind", Source: d.cfg.JobsDir, Target: jobsMount}
	}
	body := createRequest{
		Image:  d.cfg.Image,
		Cmd:    d.cmd(id),
		User:   containerUser,
		Labels: map[string]string{labelJob: id, labelNode: d.cfg.Node},
		HostConfig: hostConfig{
			Mounts:         []mount{m},
			NetworkMode:    "none",
			ReadonlyRootfs: true,
			Tmpfs:          map[string]string{"/tmp": ""},
			Memory:         d.cfg.MemoryBytes,
			NanoCpus:       d.cfg.NanoCPUs,
			CapDrop:        []string{"ALL"},
			SecurityOpt:    []string{"no-new-privileges"},
			AutoRemove:     false,
		},
	}
	var created struct {
		ID       string `json:"Id"`
		Warnings []string
	}
	q := url.Values{"name": {"saga-fl-" + id}}
	if _, err := d.call(ctx, http.MethodPost, "/containers/create", q, body, &created); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			// the trainer image is not built on this machine
			return "", fmt.Errorf("%w: %w", federated.ErrTrainerUnavailable, err)
		}
		return "", err
	}
	if created.ID == "" {
		return "", errors.New("trainer: docker create returned no container id")
	}
	for _, w := range created.Warnings {
		d.log.Warn("docker create warning", "job", id, "warning", w)
	}
	return created.ID, nil
}

// remove deletes the container with a fresh context, so it also happens after
// the caller's context is cancelled.
func (d *Docker) remove(ctx context.Context, cid string) {
	cctx, cancel := d.cleanupCtx(ctx)
	defer cancel()
	_, err := d.call(cctx, http.MethodDelete, "/containers/"+cid, url.Values{"force": {"true"}}, nil, nil)
	var apiErr *APIError
	if err != nil && !(errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound) {
		d.log.Warn("remove trainer container", "container", cid, "err", err)
	}
}

func (d *Docker) logTail(ctx context.Context, cid string) string {
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "tail": {strconv.Itoa(logTailLines)}}
	resp, err := d.call(ctx, http.MethodGet, "/containers/"+cid+"/logs", q, nil, nil)
	if err != nil {
		d.log.Warn("read trainer logs", "container", cid, "err", err)
		return ""
	}
	return demuxLogs(resp.raw, resp.contentType)
}

// Cleanup removes containers left by an earlier run of this node and leftover
// job folders. Call it once at start-up.
func (d *Docker) Cleanup(ctx context.Context) error {
	if d.off != nil {
		return d.off
	}
	if err := d.acquire(ctx); err != nil {
		return err
	}
	defer d.release()

	filters, err := json.Marshal(map[string][]string{"label": {labelNode + "=" + d.cfg.Node}})
	if err != nil {
		return err
	}
	var listed []struct {
		ID string `json:"Id"`
	}
	q := url.Values{"all": {"1"}, "filters": {string(filters)}}
	if _, err := d.call(ctx, http.MethodGet, "/containers/json", q, nil, &listed); err != nil {
		return err
	}
	var errs []error
	for _, c := range listed {
		_, err := d.call(ctx, http.MethodDelete, "/containers/"+c.ID, url.Values{"force": {"true"}}, nil, nil)
		var apiErr *APIError
		if err != nil && !(errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound) {
			errs = append(errs, err)
		}
	}
	if err := removeLeftoverJobs(d.cfg.JobsDir); err != nil {
		errs = append(errs, err)
	}
	if len(listed) > 0 {
		d.log.Info("removed leftover trainer containers", "count", len(listed))
	}
	return errors.Join(errs...)
}

// Ping checks that Docker (or the proxy in front of it) answers.
func (d *Docker) Ping(ctx context.Context) error {
	if d.off != nil {
		return d.off
	}
	_, err := d.call(ctx, http.MethodGet, "/_ping", nil, nil, nil)
	return err
}

func (d *Docker) acquire(ctx context.Context) error {
	select {
	case d.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Docker) release() { <-d.sem }

func (d *Docker) cleanupCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
}

// APIError is an error response from the Docker Engine API.
type APIError struct {
	Method, Path string
	Status       int
	Message      string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("docker %s %s: %d %s", e.Method, e.Path, e.Status, e.Message)
}

type response struct {
	raw         []byte
	contentType string
}

// call sends one request. body is JSON-encoded when not nil; a JSON response
// is decoded into out when out is not nil. Transport failures are wrapped in
// federated.ErrTrainerUnavailable, except context cancellation.
func (d *Docker) call(ctx context.Context, method, path string, q url.Values, body, out any) (response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return response{}, err
		}
		rd = bytes.NewReader(b)
	}
	u := d.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return response{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := d.http.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return response{}, fmt.Errorf("docker %s %s: %w", method, path, err)
		}
		return response{}, fmt.Errorf("%w: docker %s %s: %w", federated.ErrTrainerUnavailable, method, path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBytes))
		var m struct{ Message string }
		msg := strings.TrimSpace(string(raw))
		if json.Unmarshal(raw, &m) == nil && m.Message != "" {
			msg = m.Message
		}
		return response{}, &APIError{Method: method, Path: path, Status: resp.StatusCode, Message: msg}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxLogBytes))
	if err != nil {
		if ctx.Err() != nil {
			return response{}, fmt.Errorf("docker %s %s: %w", method, path, ctx.Err())
		}
		return response{}, fmt.Errorf("%w: docker %s %s: %w", federated.ErrTrainerUnavailable, method, path, err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return response{}, fmt.Errorf("docker %s %s: decode response: %w", method, path, err)
		}
	}
	return response{raw: raw, contentType: resp.Header.Get("Content-Type")}, nil
}
