// Command provisioner starts a new hospital node on this machine when someone registers a hospital (demo only).
//
// It issues the node's certificates with deploy/pki/pki.sh, then runs deploy/compose/extra-node.yml as its own
// compose project on free ports. The new PD joins the network through its seeds, so the other hospitals see it.
// It hands out certificates trusted by the whole network: it refuses to run without SAGA_DEMO=1 and listens on
// loopback only.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ponytail: one host, node letters d..i (ports 300k, 808k, ...); a real deployment provisions on the hospital's own
// machine through an approved join request.
const letters = "defghi"

type job struct {
	ID       string `json:"id"`
	Hospital string `json:"hospital"`
	City     string `json:"city"`
	Status   string `json:"status"` // provisioning, ready, failed, removed
	Step     string `json:"step"`
	Error    string `json:"error,omitempty"`
	WebURL   string `json:"webUrl"`
	Slot     int    `json:"slot"`
}

type provisioner struct {
	repo, pkiOut string
	state        string // jobs survive a restart in this JSON file
	pdAdmin      string // https URL of a PD admin endpoint; its node takes over what a removed node owned
	pdNode       string
	log          *slog.Logger
	mu           sync.Mutex // one node at a time: ports and letters are picked from what exists
	jobsMu       sync.Mutex
	jobs         map[string]*job
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "provisioner")
	if os.Getenv("SAGA_DEMO") != "1" {
		log.Error("refusing to run without SAGA_DEMO=1: the provisioner hands out network certificates")
		os.Exit(1)
	}
	repo, _ := filepath.Abs(env("SAGA_REPO", "."))
	cfgDir, _ := os.UserConfigDir()
	p := &provisioner{
		repo: repo, pkiOut: env("PKI_OUT", filepath.Join(repo, "deploy/pki/out")),
		state:   env("PROVISIONER_STATE", filepath.Join(cfgDir, "saga", "provisioner.json")),
		pdAdmin: env("PD_ADMIN_URL", "https://localhost:7441"), pdNode: env("PD_ADMIN_NODE", "node-a"),
		log: log, jobs: map[string]*job{},
	}
	if _, err := os.Stat(filepath.Join(p.pkiOut, "root.crt")); err != nil {
		log.Error("no network root certificate", "pki_out", p.pkiOut, "err", err)
		os.Exit(1)
	}
	if err := p.load(); err != nil {
		log.Error("read state", "path", p.state, "err", err)
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /nodes", p.create)
	mux.HandleFunc("GET /nodes", p.list)
	mux.HandleFunc("GET /nodes/{id}", p.get)
	mux.HandleFunc("DELETE /nodes/{id}", p.remove)
	mux.HandleFunc("OPTIONS /", func(w http.ResponseWriter, r *http.Request) {})
	addr := env("PROVISIONER_ADDR", "127.0.0.1:7900")
	log.Info("listening", "addr", addr, "pki_out", p.pkiOut, "state", p.state)
	srv := &http.Server{Addr: addr, Handler: cors(mux), ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// localOrigin reports whether origin is a web app served from this machine (scheme http, host localhost or 127.0.0.1).
func localOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.Path != "" {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1"
}

// cors lets the web app of any local node call the provisioner, and nothing else: a page on another site, or a
// rebound DNS name, cannot start a node from the visitor's browser.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, _, _ := strings.Cut(r.Host, ":"); h != "localhost" && h != "127.0.0.1" {
			fail(w, 403, "forbidden", "Call the provisioner as localhost", nil)
			return
		}
		o := r.Header.Get("Origin")
		if o != "" && !localOrigin(o) {
			fail(w, 403, "forbidden", "Origin not allowed", nil)
			return
		}
		if o != "" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Vary", "Origin")
		}
		// JSON only: a form or text/plain POST skips the CORS preflight.
		if r.Method == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			fail(w, 415, "unsupported_media_type", "Send application/json", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, msg string, fields map[string]string) {
	writeJSON(w, status, map[string]any{"error": code, "message": msg, "fields": fields})
}

func (p *provisioner) create(w http.ResponseWriter, r *http.Request) {
	var in struct{ Hospital, City string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		fail(w, 400, "invalid", "Send {hospital, city} as JSON", nil)
		return
	}
	in.Hospital, in.City = strings.TrimSpace(in.Hospital), strings.TrimSpace(in.City)
	fields := map[string]string{}
	if in.Hospital == "" || len(in.Hospital) > 80 {
		fields["hospital"] = "Enter the hospital name"
	}
	if in.City == "" || len(in.City) > 80 {
		fields["city"] = "Enter the city"
	}
	if len(fields) > 0 {
		fail(w, 422, "validation", "Check the highlighted fields", fields)
		return
	}
	j := &job{Hospital: in.Hospital, City: in.City, Status: "provisioning", Step: "queued"}
	go p.run(j)
	// The id is known once a letter is free; wait for it briefly so the client can poll.
	for range 50 {
		if id := p.snapshot(j).ID; id != "" || p.snapshot(j).Status == "failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	writeJSON(w, 202, p.snapshot(j))
}

func (p *provisioner) get(w http.ResponseWriter, r *http.Request) {
	p.jobsMu.Lock()
	j, ok := p.jobs[r.PathValue("id")]
	p.jobsMu.Unlock()
	if !ok {
		fail(w, 404, "not_found", "No node is being provisioned with this id", nil)
		return
	}
	writeJSON(w, 200, p.snapshot(j))
}

func (p *provisioner) list(w http.ResponseWriter, _ *http.Request) {
	p.jobsMu.Lock()
	out := make([]job, 0, len(p.jobs))
	for _, j := range p.jobs {
		out = append(out, *j)
	}
	p.jobsMu.Unlock()
	slices.SortFunc(out, func(a, b job) int { return cmp.Compare(a.ID, b.ID) })
	writeJSON(w, 200, out)
}

// remove takes a node out of the network for good: PD decommissions it (its data goes to pdNode), then its
// containers and volumes go. Its certificates stay, so its id is never handed out again.
func (p *provisioner) remove(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock() // not while a node is starting
	defer p.mu.Unlock()
	p.jobsMu.Lock()
	j, ok := p.jobs[r.PathValue("id")]
	p.jobsMu.Unlock()
	if !ok {
		fail(w, 404, "not_found", "This provisioner did not start this node", nil)
		return
	}
	cur := p.snapshot(j)
	if cur.Status == "removed" {
		writeJSON(w, 200, cur)
		return
	}
	log := p.log.With("node", cur.ID)
	if err := p.decommission(r.Context(), cur.ID); err != nil {
		log.Error("decommission", "err", err)
		fail(w, 502, "pd", "PD refused to remove the node: "+err.Error(), nil)
		return
	}
	c := exec.CommandContext(r.Context(), "docker", "compose", "-p", "saga-"+cur.ID, "-f", filepath.Join(p.repo, "deploy/compose/extra-node.yml"), "down", "-v")
	c.Dir, c.Env = p.repo, append(os.Environ(), p.nodeEnv(cur.Slot, cur.ID, &cur)...)
	if out, err := c.CombinedOutput(); err != nil {
		log.Error("compose down", "err", err, "output", tail(string(out), 2000))
		fail(w, 500, "compose", "The node left the network but its containers did not stop: "+tail(string(out), 300), nil)
		return
	}
	log.Info("node removed")
	p.set(j, func(j *job) { j.Status, j.Step, j.Error = "removed", "removed", "" })
	writeJSON(w, 200, p.snapshot(j))
}

func (p *provisioner) decommission(ctx context.Context, id string) error {
	client, err := p.adminClient()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]string{"new_owner": p.pdNode})
	req, err := http.NewRequestWithContext(ctx, "POST", p.pdAdmin+"/members/"+url.PathEscape(id)+"/decommission", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 || res.StatusCode/100 == 2 { // 404: it never joined, nothing to undo
		return nil
	}
	var e struct{ Error string }
	_ = json.NewDecoder(res.Body).Decode(&e)
	return fmt.Errorf("%d %s", res.StatusCode, e.Error)
}

// adminClient speaks mTLS to the PD admin endpoint with an admin certificate it makes once with pki.sh.
func (p *provisioner) adminClient() (*http.Client, error) {
	dir := filepath.Join(p.pkiOut, "offline", "admin")
	crt, key := filepath.Join(dir, "provisioner.crt"), filepath.Join(dir, "provisioner.key")
	if _, err := os.Stat(crt); err != nil {
		out, err := exec.Command(filepath.Join(p.repo, "deploy/pki/pki.sh"), "--node-dir", p.pkiOut, "new-admin", "provisioner").CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("pki.sh new-admin: %v: %s", err, tail(string(out), 300))
		}
	}
	kp, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		return nil, err
	}
	root, err := os.ReadFile(filepath.Join(p.pkiOut, "root.crt"))
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(root)
	cfg := &tls.Config{Certificates: []tls.Certificate{kp}, RootCAs: pool, ServerName: "pd." + p.pdNode + ".saga", MinVersion: tls.VersionTLS13}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 20 * time.Second}, nil
}

// load reads the jobs of an earlier run. A node that was still starting is unknown: say so rather than guess.
func (p *provisioner) load() error {
	b, err := os.ReadFile(p.state)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var jobs []*job
	if err := json.Unmarshal(b, &jobs); err != nil {
		return err
	}
	for _, j := range jobs {
		if j.Status == "provisioning" {
			j.Status, j.Error = "failed", "The provisioner restarted while this node was starting: remove it and register again"
		}
		p.jobs[j.ID] = j
	}
	return nil
}

// save writes every job; the caller holds jobsMu.
func (p *provisioner) save() {
	jobs := make([]*job, 0, len(p.jobs))
	for _, j := range p.jobs {
		jobs = append(jobs, j)
	}
	b, _ := json.MarshalIndent(jobs, "", "  ")
	tmp := p.state + ".tmp"
	if err := os.MkdirAll(filepath.Dir(p.state), 0o700); err == nil {
		err = os.WriteFile(tmp, b, 0o600)
		if err == nil {
			err = os.Rename(tmp, p.state)
		}
		if err != nil {
			p.log.Error("write state", "path", p.state, "err", err)
		}
	}
}

func (p *provisioner) snapshot(j *job) job {
	p.jobsMu.Lock()
	defer p.jobsMu.Unlock()
	return *j
}

func (p *provisioner) set(j *job, f func(*job)) {
	p.jobsMu.Lock()
	defer p.jobsMu.Unlock()
	f(j)
	if j.ID != "" {
		p.save()
	}
}

func (p *provisioner) run(j *job) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k, id := p.freeNode()
	if id == "" {
		p.set(j, func(j *job) {
			j.Status, j.Error = "failed", "No free node slot left on this machine (node-d to node-i)"
		})
		return
	}
	p.set(j, func(j *job) {
		j.ID, j.WebURL, j.Step, j.Slot = id, fmt.Sprintf("http://localhost:%d", 3000+k), "certificates", k
		p.jobs[id] = j
	})
	log := p.log.With("node", id, "hospital", j.Hospital)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	pki := filepath.Join(p.repo, "deploy/pki/pki.sh")
	steps := []struct {
		name string
		cmd  []string
	}{
		{"certificates", []string{pki, "new-node", id}},
		{"certificates", []string{pki, "issue", id}},
		{"certificates", []string{pki, "backup-key", id}}, // age key the node's backup service encrypts to
		{"starting", []string{"docker", "compose", "-p", "saga-" + id, "-f", filepath.Join(p.repo, "deploy/compose/extra-node.yml"), "up", "-d", "--wait"}},
	}
	for _, s := range steps {
		p.set(j, func(j *job) { j.Step = s.name })
		c := exec.CommandContext(ctx, s.cmd[0], s.cmd[1:]...)
		c.Dir = p.repo
		c.Env = append(os.Environ(), p.nodeEnv(k, id, j)...)
		out, err := c.CombinedOutput()
		if err != nil {
			log.Error("provision step failed", "step", s.name, "err", err, "output", tail(string(out), 2000))
			p.set(j, func(j *job) {
				j.Status, j.Error = "failed", fmt.Sprintf("%s failed: %s", s.name, tail(string(out), 300))
			})
			return
		}
	}
	log.Info("node ready", "web", j.WebURL)
	p.set(j, func(j *job) { j.Status, j.Step = "ready", "ready" })
}

func (p *provisioner) nodeEnv(k int, id string, j *job) []string {
	port := func(name string, base int) string { return fmt.Sprintf("%s=%d", name, base+k) }
	return []string{
		"PKI_OUT=" + p.pkiOut, "EXTRA_NODE=" + id, "PROFILE_NAME=" + j.Hospital, "PROFILE_CITY=" + j.City,
		port("WEB_PORT", 3000), port("API_PORT", 8080), port("PG_PORT", 5440), port("NATS_PORT", 4230),
		port("NATS_MON_PORT", 8230), port("PD_HTTP_PORT", 7080), port("PD_PORT", 7000), port("PD_ADMIN_PORT", 7440),
		port("BACKUP_PORT", 9180),
	}
}

// freeNode returns the first node letter with neither certificates nor a running project.
func (p *provisioner) freeNode() (int, string) {
	for i, l := range letters {
		id := "node-" + string(l)
		if _, err := os.Stat(filepath.Join(p.pkiOut, id)); !errors.Is(err, os.ErrNotExist) {
			continue
		}
		return 4 + i, id
	}
	return 0, ""
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
