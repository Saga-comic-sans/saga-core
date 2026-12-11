//go:build chaos

package chaos

import (
	"bytes"
	"context"
	stdjson "encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"github.com/hikiuzrx/saga/internal/node/natsio"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

const (
	admin    = "yacine.haddad@chu-alger.dz"
	password = "saga-demo-2026"
)

var nodes = map[string]struct {
	api, db, nats string
}{
	"node-a": {"http://localhost:8081", "postgres://saga:saga@localhost:5441/saga?sslmode=disable", "tls://localhost:4231"},
	"node-b": {"http://localhost:8082", "postgres://saga:saga@localhost:5442/saga?sslmode=disable", "tls://localhost:4232"},
	"node-c": {"http://localhost:8083", "postgres://saga:saga@localhost:5443/saga?sslmode=disable", "tls://localhost:4233"},
}

var pki = filepath.Join("..", "..", "..", "deploy", "pki", "out")

func grpcFiles(node string) natsio.TLSFiles {
	d := filepath.Join(pki, node)
	return natsio.TLSFiles{Cert: filepath.Join(d, "grpc.chain.crt"), Key: filepath.Join(d, "grpc.key"), Root: filepath.Join(pki, "root.crt")}
}

type client struct {
	t    *testing.T
	base string
	c    *http.Client
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var r *bytes.Reader
	if body != nil {
		b, _ := stdjson.Marshal(body)
		r = bytes.NewReader(b)
	} else {
		r = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, c.base+path, r)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("content-type", "application/json")
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = stdjson.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func adminClient(t *testing.T, node string) *client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: nodes[node].api + "/api/v1", c: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
	if st, b := c.do("POST", "/auth/sign-in", map[string]string{"email": admin, "password": password}); st != 200 {
		t.Fatalf("%s sign in: %d %v", node, st, b)
	}
	st, b := c.do("GET", "/dev/second-factor", nil)
	if st != 200 {
		t.Fatalf("%s second factor code: %d %v", node, st, b)
	}
	if st, b := c.do("POST", "/auth/second-factor", map[string]string{"code": b["code"].(string)}); st != 204 {
		t.Fatalf("%s second factor: %d %v", node, st, b)
	}
	return c
}

func ping(t *testing.T, c *client, to string) string {
	t.Helper()
	st, b := c.do("POST", "/dev/ping", map[string]string{"to": to})
	if st != 202 {
		t.Fatalf("ping %s: %d %v", to, st, b)
	}
	return b["eventId"].(string)
}

func db(t *testing.T, node string) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(context.Background(), nodes[node].db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func count(t *testing.T, p *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := p.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func inboxCount(t *testing.T, p *pgxpool.Pool, eventID string) int {
	return count(t, p, "SELECT count(*) FROM inbox WHERE event_id = $1", eventID)
}

func eventually(t *testing.T, within time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("not within %s: %s", within, what)
}

func healthz(t *testing.T, node string) map[string]any {
	t.Helper()
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(nodes[node].api + "/healthz")
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = stdjson.NewDecoder(res.Body).Decode(&out)
	return out
}

func peerNATS(h map[string]any, peer string) string {
	n, _ := h["nats"].(map[string]any)
	ps, _ := n["peers"].(map[string]any)
	p, _ := ps[peer].(map[string]any)
	s, _ := p["nats"].(string)
	return s
}

func outboxStat(h map[string]any, key string) float64 {
	o, _ := h["outbox"].(map[string]any)
	v, _ := o[key].(float64)
	return v
}

func docker(t *testing.T, args ...string) {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func pairNetwork(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return "saga-wan-" + a + b
}

func cut(t *testing.T, a, b string) {
	t.Helper()
	nw := pairNetwork(a, b)
	for _, h := range []string{a, b} {
		for _, svc := range []string{"nats", "node"} {
			docker(t, "network", "disconnect", nw, "saga-"+svc+"-"+h)
		}
	}
}

func link(t *testing.T, a, b string) {
	t.Helper()
	nw := pairNetwork(a, b)
	for _, h := range []string{a, b} {
		docker(t, "network", "connect", "--alias", "nats.node-"+h+".saga", nw, "saga-nats-"+h)
		docker(t, "network", "connect", "--alias", "grpc.node-"+h+".saga", nw, "saga-node-"+h)
	}
}

// connect dials node's NATS from the host as the holder of files (another node's grpc identity).
func connect(t *testing.T, node string, files natsio.TLSFiles) (*nats.Conn, chan error) {
	t.Helper()
	tlsCfg, err := mtls.ClientConfig(files.Cert, files.Key, files.Root, "nats."+node+".saga")
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 16)
	var nc *nats.Conn
	for attempt := 0; ; attempt++ {
		nc, err = nats.Connect(nodes[node].nats, nats.Secure(tlsCfg), nats.Timeout(5*time.Second),
			nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) { errs <- err }))
		if err == nil {
			break
		}
		if attempt == 20 {
			t.Fatalf("connect %s: %v", node, err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Cleanup(nc.Close)
	return nc, errs
}

func waitHealthy(t *testing.T) {
	t.Helper()
	for n := range nodes {
		eventually(t, 90*time.Second, n+" healthy with both peers reachable", func() bool {
			h := healthz(t, n)
			if h["status"] != "ok" {
				return false
			}
			for p := range nodes {
				if p != n && peerNATS(h, p) != "ok" {
					return false
				}
			}
			return true
		})
	}
}

func mustf(t *testing.T, cond bool, format string, args ...any) {
	t.Helper()
	if !cond {
		t.Fatalf(format, args...)
	}
}
