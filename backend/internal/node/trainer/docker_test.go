package trainer

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain/federated"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// fakeEngine is a minimal Docker Engine API. Starting a container plays the
// trainer: it writes result (when set) into the job folder.
type fakeEngine struct {
	t       *testing.T
	jobsDir string

	result     []byte // written to result.json on start; nil = none
	exitCode   int
	block      bool   // wait never returns until the client gives up
	createErr  int    // status returned by create, 0 = success
	startErr   int    // status returned by start, 0 = success
	logs       []byte // logs body, multiplexed
	containers []string

	mu      sync.Mutex
	calls   []string
	created createRequest
	jobSeen map[string][]byte // job folder content at start
}

func (f *fakeEngine) record(r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/"+APIVersion)
	if r.URL.RawQuery != "" && r.Method == http.MethodDelete {
		call += "?" + r.URL.RawQuery
	}
	f.calls = append(f.calls, call)
}

// Snapshot returns the last create body and the job folder seen at start.
func (f *fakeEngine) Snapshot() (createRequest, map[string][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created, f.jobSeen
}

func (f *fakeEngine) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func apiError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": msg})
}

func (f *fakeEngine) handler() http.Handler {
	mux := http.NewServeMux()
	p := "/" + APIVersion
	mux.HandleFunc("GET "+p+"/_ping", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "OK") })
	mux.HandleFunc("POST "+p+"/containers/create", func(w http.ResponseWriter, r *http.Request) {
		if f.createErr != 0 {
			apiError(w, f.createErr, "No such image: saga/trainer:dev")
			return
		}
		var body createRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			apiError(w, http.StatusBadRequest, err.Error())
			return
		}
		f.mu.Lock()
		f.created = body
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"Id": "c1", "Warnings": []string{}})
	})
	mux.HandleFunc("POST "+p+"/containers/{id}/start", func(w http.ResponseWriter, _ *http.Request) {
		if f.startErr != 0 {
			apiError(w, f.startErr, "start failed: boom")
			return
		}
		f.mu.Lock()
		dir := filepath.Join(f.jobsDir, f.created.Labels[labelJob])
		f.mu.Unlock()
		seen := map[string][]byte{}
		_ = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				b, _ := os.ReadFile(path)
				rel, _ := filepath.Rel(dir, path)
				seen[filepath.ToSlash(rel)] = b
			}
			return nil
		})
		f.mu.Lock()
		f.jobSeen = seen
		f.mu.Unlock()
		if f.result != nil {
			if err := os.WriteFile(filepath.Join(dir, resultFile), f.result, 0o644); err != nil {
				f.t.Errorf("fake trainer: %v", err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST "+p+"/containers/{id}/wait", func(w http.ResponseWriter, r *http.Request) {
		if f.block {
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"StatusCode": f.exitCode})
	})
	mux.HandleFunc("POST "+p+"/containers/{id}/kill", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+p+"/containers/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("tail") != "200" || q.Get("stdout") != "1" || q.Get("stderr") != "1" {
			f.t.Errorf("logs query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
		_, _ = w.Write(f.logs)
	})
	mux.HandleFunc("DELETE "+p+"/containers/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+p+"/containers/json", func(w http.ResponseWriter, r *http.Request) {
		var filters map[string][]string
		if err := json.Unmarshal([]byte(r.URL.Query().Get("filters")), &filters); err != nil {
			apiError(w, http.StatusBadRequest, err.Error())
			return
		}
		if r.URL.Query().Get("all") != "1" || !reflect.DeepEqual(filters, map[string][]string{"label": {"saga.node=node-a"}}) {
			f.t.Errorf("list query = %s", r.URL.RawQuery)
		}
		var out []map[string]string
		for _, id := range f.containers {
			out = append(out, map[string]string{"Id": id})
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.record(r)
		mux.ServeHTTP(w, r)
	})
}

func frame(stream byte, s string) []byte {
	h := make([]byte, 8, 8+len(s))
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
	return append(h, s...)
}

func newFake(t *testing.T, f *fakeEngine) (*Docker, *fakeEngine) {
	t.Helper()
	f.t = t
	f.jobsDir = t.TempDir()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	d := New(Config{
		Host: "tcp://" + srv.Listener.Addr().String(), Image: "saga/trainer:dev", Volume: "saga-fl-jobs-a",
		JobsDir: f.jobsDir, Node: "node-a", Timeout: 100 * time.Millisecond,
	}, nil)
	return d, f
}

func sampleJob() federated.Job {
	return federated.Job{
		ID: uuid.New(), Command: federated.CmdTrain, Task: "critical_risk", ModelKind: "mlp", Origin: "node-a",
		Hyperparams: map[string]any{"seed": 42},
		Inputs:      map[string]any{"train": "train.csv"},
		Files: map[string][]byte{
			"train.csv":           []byte("age,label\n70,1\n"),
			"updates/node-b.json": []byte(`{"n":1}`),
		},
	}
}

func TestRunHappyPath(t *testing.T) {
	t.Parallel()
	d, f := newFake(t, &fakeEngine{
		result: []byte(`{"ok":true}`),
		logs:   append(frame(1, "training\n"), frame(2, "warn: slow\n")...),
	})
	job := sampleJob()
	id := job.ID.String()

	res, err := d.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	created, seen := f.Snapshot()
	if string(res.Output) != `{"ok":true}` || res.ExitCode != 0 || res.LogTail != "training\nwarn: slow" {
		t.Fatalf("result = %+v (output %q)", res, res.Output)
	}

	want := createRequest{
		Image:  "saga/trainer:dev",
		Cmd:    []string{"python", "-m", "saga_trainer", "/jobs/" + id + "/job.json"},
		User:   "65532:65532",
		Labels: map[string]string{"saga.fl.job": id, "saga.node": "node-a"},
		HostConfig: hostConfig{
			Mounts:         []mount{{Type: "volume", Source: "saga-fl-jobs-a", Target: "/jobs"}},
			NetworkMode:    "none",
			ReadonlyRootfs: true,
			Tmpfs:          map[string]string{"/tmp": ""},
			Memory:         1 << 30,
			NanoCpus:       2_000_000_000,
			CapDrop:        []string{"ALL"},
			SecurityOpt:    []string{"no-new-privileges"},
		},
	}
	if !reflect.DeepEqual(created, want) {
		t.Fatalf("create body\n got  %+v\n want %+v", created, want)
	}

	var jf federated.JobFile
	if err := json.Unmarshal(seen["job.json"], &jf); err != nil {
		t.Fatalf("job.json: %v", err)
	}
	if jf.JobID != id || jf.Command != "train" || jf.Output != "result.json" || jf.Schema != federated.JobSchema {
		t.Fatalf("job.json = %+v", jf)
	}
	if string(seen["train.csv"]) != "age,label\n70,1\n" || string(seen["updates/node-b.json"]) != `{"n":1}` {
		t.Fatalf("job folder = %v", seen)
	}

	wantCalls := []string{
		"POST /containers/create", "POST /containers/c1/start", "POST /containers/c1/wait",
		"GET /containers/c1/logs", "DELETE /containers/c1?force=true",
	}
	if got := f.Calls(); !slices.Equal(got, wantCalls) {
		t.Fatalf("calls = %v, want %v", got, wantCalls)
	}
	if _, err := os.Stat(filepath.Join(f.jobsDir, id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("job folder not removed: %v", err)
	}
}

func TestRunOutcomes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		fake       *fakeEngine
		wantErr    error
		wantMsg    string
		wantOutput string
		wantExit   int
		wantCalls  []string
	}{
		{
			name:       "non-zero exit is not an error",
			fake:       &fakeEngine{result: []byte(`{"ok":false,"error":"bad input"}`), exitCode: 2},
			wantOutput: `{"ok":false,"error":"bad input"}`,
			wantExit:   2,
		},
		{
			name:     "missing result.json gives nil output",
			fake:     &fakeEngine{exitCode: 1},
			wantExit: 1,
		},
		{
			name:      "timeout kills and removes",
			fake:      &fakeEngine{block: true},
			wantErr:   federated.ErrTrainerTimeout,
			wantCalls: []string{"POST /containers/c1/kill", "DELETE /containers/c1?force=true"},
		},
		{
			name:      "missing image is unavailable",
			fake:      &fakeEngine{createErr: http.StatusNotFound},
			wantErr:   federated.ErrTrainerUnavailable,
			wantMsg:   "No such image",
			wantCalls: []string{"POST /containers/create"},
		},
		{
			name:      "docker error keeps its message and still removes",
			fake:      &fakeEngine{startErr: http.StatusInternalServerError},
			wantMsg:   "start failed: boom",
			wantCalls: []string{"POST /containers/c1/start", "DELETE /containers/c1?force=true"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, f := newFake(t, tt.fake)
			job := sampleJob()
			res, err := d.Run(context.Background(), job)
			switch {
			case tt.wantErr != nil || tt.wantMsg != "":
				if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) || !strings.Contains(err.Error(), tt.wantMsg) {
					t.Fatalf("err = %v, want %v containing %q", err, tt.wantErr, tt.wantMsg)
				}
			case err != nil:
				t.Fatal(err)
			default:
				if string(res.Output) != tt.wantOutput || (tt.wantOutput == "" && res.Output != nil) || res.ExitCode != tt.wantExit {
					t.Fatalf("result = %+v (output %q)", res, res.Output)
				}
			}
			calls := f.Calls()
			for _, c := range tt.wantCalls {
				if !slices.Contains(calls, c) {
					t.Fatalf("calls = %v, missing %q", calls, c)
				}
			}
			if _, err := os.Stat(filepath.Join(f.jobsDir, job.ID.String())); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("job folder not removed: %v", err)
			}
		})
	}
}

func TestRunBindMountWithoutVolume(t *testing.T) {
	t.Parallel()
	d, f := newFake(t, &fakeEngine{result: []byte(`{"ok":true}`)})
	d = New(Config{Host: d.cfg.Host, Image: "saga/trainer:dev", JobsDir: f.jobsDir, Node: "node-a"}, nil)
	if _, err := d.Run(context.Background(), sampleJob()); err != nil {
		t.Fatal(err)
	}
	created, _ := f.Snapshot()
	want := []mount{{Type: "bind", Source: f.jobsDir, Target: "/jobs"}}
	if got := created.HostConfig.Mounts; !reflect.DeepEqual(got, want) || !filepath.IsAbs(got[0].Source) {
		t.Fatalf("mounts = %+v, want %+v", got, want)
	}
}

func TestRunRejectsUnsafeFiles(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"../escape.csv", "/etc/passwd", "updates/../../x", "", "job.json", "result.json"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, f := newFake(t, &fakeEngine{})
			job := sampleJob()
			job.Files[name] = []byte("x")
			if _, err := d.Run(context.Background(), job); err == nil {
				t.Fatal("want an error")
			}
			if calls := f.Calls(); len(calls) != 0 {
				t.Fatalf("docker was called: %v", calls)
			}
			if entries, _ := os.ReadDir(f.jobsDir); len(entries) != 0 {
				t.Fatalf("jobs folder not empty: %v", entries)
			}
		})
	}
}

func TestUnavailable(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := "tcp://" + l.Addr().String()
	_ = l.Close()

	tests := []struct{ name, host string }{
		{name: "empty host", host: ""},
		{name: "bad scheme", host: "https://docker:2376"},
		{name: "connection refused", host: refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := New(Config{Host: tt.host, Image: "saga/trainer:dev", JobsDir: t.TempDir(), Node: "node-a"}, nil)
			if _, err := d.Run(context.Background(), sampleJob()); !errors.Is(err, federated.ErrTrainerUnavailable) {
				t.Fatalf("Run err = %v", err)
			}
			if err := d.Ping(context.Background()); !errors.Is(err, federated.ErrTrainerUnavailable) {
				t.Fatalf("Ping err = %v", err)
			}
			if err := d.Cleanup(context.Background()); !errors.Is(err, federated.ErrTrainerUnavailable) {
				t.Fatalf("Cleanup err = %v", err)
			}
		})
	}
}

func TestPing(t *testing.T) {
	t.Parallel()
	d, f := newFake(t, &fakeEngine{})
	if err := d.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.Calls(); !slices.Equal(got, []string{"GET /_ping"}) {
		t.Fatalf("calls = %v", got)
	}
}

func TestCleanup(t *testing.T) {
	t.Parallel()
	d, f := newFake(t, &fakeEngine{containers: []string{"old1", "old2"}})
	leftover := filepath.Join(f.jobsDir, uuid.New().String())
	other := filepath.Join(f.jobsDir, "keep-me")
	for _, p := range []string{leftover, other} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"GET /containers/json", "DELETE /containers/old1?force=true", "DELETE /containers/old2?force=true"}
	if got := f.Calls(); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leftover job folder kept: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated folder removed: %v", err)
	}
}

func TestRunOneAtATime(t *testing.T) {
	t.Parallel()
	d, _ := newFake(t, &fakeEngine{})
	d.sem <- struct{}{} // a job is running
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := d.Run(ctx, sampleJob()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded while waiting for the slot", err)
	}
}

func TestEndpoint(t *testing.T) {
	t.Parallel()
	tests := []struct{ host, want, wantErr string }{
		{host: "tcp://docker-proxy-a:2375", want: "http://docker-proxy-a:2375"},
		{host: "http://127.0.0.1:2375", want: "http://127.0.0.1:2375"},
		{host: "unix:///var/run/docker.sock", want: "http://docker"},
		{host: "tcp://", wantErr: "missing host"},
		{host: "unix://", wantErr: "missing socket path"},
		{host: "ssh://me@host", wantErr: "scheme"},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			t.Parallel()
			got, _, err := endpoint(tt.host)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestDemuxLogs(t *testing.T) {
	t.Parallel()
	mixed := append(frame(1, "line 1\n"), frame(2, "err 1\n")...)
	mixed = append(mixed, frame(1, "line 2\n")...)
	tests := []struct {
		name, contentType, want string
		raw                     []byte
	}{
		{name: "stdout and stderr frames", raw: mixed, want: "line 1\nerr 1\nline 2"},
		{name: "truncated last frame", raw: frame(1, "complete\n")[:12], want: "comp"},
		{name: "plain text", raw: []byte("no header here\n"), want: "no header here"},
		{name: "raw stream content type", contentType: rawStream, raw: frame(1, "x"), want: string(frame(1, "x"))},
		{name: "empty", raw: nil, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := demuxLogs(tt.raw, tt.contentType); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestRealDocker runs a stand-in trainer (busybox in the given image) against
// a real Docker daemon or socket proxy. Opt-in:
//
//	SAGA_TRAINER_DOCKER_TEST=1 FL_DOCKER_HOST=tcp://proxy:2375 FL_JOBS_VOLUME=<volume>
//	FL_JOBS_DIR=<where this process sees the volume> FL_TEST_IMAGE=alpine:3.22
func TestRealDocker(t *testing.T) {
	if os.Getenv("SAGA_TRAINER_DOCKER_TEST") != "1" {
		t.Skip("set SAGA_TRAINER_DOCKER_TEST=1 to run against a real Docker daemon")
	}
	d := New(Config{
		Host: os.Getenv("FL_DOCKER_HOST"), Image: os.Getenv("FL_TEST_IMAGE"), Volume: os.Getenv("FL_JOBS_VOLUME"),
		JobsDir: os.Getenv("FL_JOBS_DIR"), Node: "node-test", Timeout: 30 * time.Second,
	}, nil)
	ctx := context.Background()
	if err := d.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	d.cmd = func(id string) []string {
		dir := jobsMount + "/" + id
		return []string{"sh", "-c", "test -s " + dir + "/job.json && test -s " + dir + "/updates/node-b.json && " +
			"echo '{\"ok\":true}' > " + dir + "/result.json && echo hello from trainer && " +
			"echo to stderr >&2 && id -u && (wget -q -T 2 -O /dev/null http://1.1.1.1 && echo NET || echo nonet) && " +
			"(touch /rootfs-write 2>/dev/null && echo RW || echo rofs) && exit 3"}
	}
	res, err := d.Run(ctx, sampleJob())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("exit=%d output=%s logs=%q", res.ExitCode, res.Output, res.LogTail)
	if res.ExitCode != 3 || strings.TrimSpace(string(res.Output)) != `{"ok":true}` {
		t.Fatalf("result = %+v", res)
	}
	for _, want := range []string{"hello from trainer", "to stderr", "65532", "nonet", "rofs"} {
		if !strings.Contains(res.LogTail, want) {
			t.Fatalf("logs %q missing %q", res.LogTail, want)
		}
	}

	d.cfg.Timeout = time.Second
	d.cmd = func(string) []string { return []string{"sleep", "30"} }
	if _, err := d.Run(ctx, sampleJob()); !errors.Is(err, federated.ErrTrainerTimeout) {
		t.Fatalf("err = %v, want timeout", err)
	}
}
