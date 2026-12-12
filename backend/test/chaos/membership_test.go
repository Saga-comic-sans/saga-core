//go:build chaos

package chaos

import (
	"context"
	stdjson "encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

var (
	repoRoot   = filepath.Join("..", "..", "..")
	extraFile  = filepath.Join(repoRoot, "deploy", "compose", "extra-node.yml")
	natsHTTP   = map[string]string{"node-a": "http://localhost:8231", "node-b": "http://localhost:8232", "node-c": "http://localhost:8233"}
	extraNATS  = "http://localhost:8239"
	extraDB    = "postgres://saga:saga@localhost:5449/saga?sslmode=disable"
	extraNodes = []string{"node-a", "node-b", "node-c"}
)

func run(t *testing.T, env []string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func startExtra(t *testing.T) string {
	t.Helper()
	return startExtraNamed(t, fmt.Sprintf("node-x%d", time.Now().UnixNano()%1_000_000_000))
}

func startExtraNamed(t *testing.T, id string) string {
	t.Helper()
	ensurePDVoters(t)
	compose := []string{"compose", "-f", "deploy/compose/extra-node.yml"}
	env := []string{"EXTRA_NODE=" + id}
	run(t, env, "docker", append(compose, "down", "-v")...)
	run(t, nil, "make", "-s", "certs-node", "NODE="+id)
	t.Cleanup(func() {
		if pdStatusOf(id) == "approved" {
			adminPD(t, "/members/"+id+"/revoke", "")
		}
		cmd := exec.Command("docker", append(compose, "down", "-v")...)
		cmd.Dir, cmd.Env = repoRoot, append(os.Environ(), env...)
		_ = cmd.Run()
		_ = os.RemoveAll(filepath.Join(pki, id))
	})
	run(t, env, "docker", append(compose, "up", "-d", "--wait")...)
	eventually(t, 90*time.Second, id+" approved in PD", func() bool { return pdStatusOf(id) == "approved" })
	return id
}

func pdStatusOf(node string) string {
	ms, err := readPDMembers("node-a")
	if err != nil {
		return ""
	}
	for _, m := range ms {
		if m.NodeID == node {
			return m.Status
		}
	}
	return ""
}

func consumers(t *testing.T, url string) map[string]time.Time {
	t.Helper()
	out := map[string]time.Time{}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(url + "/jsz?consumers=true")
	if err != nil {
		return out
	}
	defer res.Body.Close()
	var body struct {
		Accounts []struct {
			Streams []struct {
				Consumers []struct {
					Name    string    `json:"name"`
					Created time.Time `json:"created"`
				} `json:"consumer_detail"`
			} `json:"stream_detail"`
		} `json:"account_details"`
	}
	_ = stdjson.NewDecoder(res.Body).Decode(&body)
	for _, a := range body.Accounts {
		for _, s := range a.Streams {
			for _, c := range s.Consumers {
				out[c.Name] = c.Created
			}
		}
	}
	return out
}

func started(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, h := range []string{"a", "b", "c"} {
		for _, svc := range []string{"node", "nats", "pd"} {
			name := "saga-" + svc + "-" + h
			b, err := exec.Command("docker", "inspect", "-f", "{{.State.StartedAt}}", name).Output()
			if err != nil {
				t.Fatalf("inspect %s: %v", name, err)
			}
			out[name] = strings.TrimSpace(string(b))
		}
	}
	return out
}

func clusterSource(t *testing.T, node string) string {
	c, _ := healthz(t, node)["cluster"].(map[string]any)
	s, _ := c["source"].(string)
	return s
}

func pingStatus(t *testing.T, c *client, to string) int {
	t.Helper()
	st, _ := c.do("POST", "/dev/ping", map[string]string{"to": to})
	return st
}

func pingProcessed(t *testing.T, from, to string, p *pgxpool.Pool) {
	t.Helper()
	id := ping(t, adminClient(t, from), to)
	eventually(t, 30*time.Second, from+" -> "+to+" ping processed", func() bool { return inboxCount(t, p, id) == 1 })
}

func adminPD(t *testing.T, path, body string) {
	t.Helper()
	res, err := pdAdmin(t, "node-a").Post("https://"+pdAdminPorts["node-a"]+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST %s: %d", path, res.StatusCode)
	}
}

// M1. Every node's peers table matches PD, and no container is configured with PEERS.
func TestMembershipFromPD(t *testing.T) {
	ensurePDVoters(t)
	waitHealthy(t)
	for _, n := range extraNodes {
		for _, c := range []string{"saga-node-" + n[5:], "saga-nats-" + n[5:]} {
			out, err := exec.Command("docker", "inspect", "-f", "{{range .Config.Env}}{{println .}}{{end}}", c).Output()
			if err != nil {
				t.Fatal(err)
			}
			mustf(t, !strings.Contains(string(out), "PEERS="), "%s is configured with PEERS", c)
		}
	}
	ms, err := readPDMembers("node-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range extraNodes {
		eventually(t, 30*time.Second, n+" peers match PD and cluster.source = pd", func() bool {
			var want []string
			for _, m := range ms {
				if m.Status == "approved" && m.NodeID != n {
					want = append(want, m.NodeID)
				}
			}
			rows, err := db(t, n).Query(context.Background(), "SELECT node_id FROM peers WHERE NOT is_self AND removed_at IS NULL ORDER BY node_id")
			if err != nil {
				return false
			}
			var got []string
			for rows.Next() {
				var id string
				_ = rows.Scan(&id)
				got = append(got, id)
			}
			rows.Close()
			slices.Sort(want)
			return slices.Equal(got, want) && clusterSource(t, n) == "pd"
		})
	}
}

// M2 + M3. A node added live gets consumers everywhere and receives a ping once; revoking it removes it again.
func TestMembershipAddThenRevoke(t *testing.T) {
	waitHealthy(t)
	before := started(t)
	x := startExtra(t)

	eventually(t, 60*time.Second, "to-"+x+" on a, b, c and "+x+" consumers for a, b, c", func() bool {
		for _, n := range extraNodes {
			if _, ok := consumers(t, natsHTTP[n])["to-"+x]; !ok {
				return false
			}
		}
		cs := consumers(t, extraNATS)
		for _, n := range extraNodes {
			if _, ok := cs["to-"+n]; !ok {
				return false
			}
		}
		return true
	})
	xdb, err := pgxpool.New(context.Background(), extraDB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(xdb.Close)
	id := ping(t, adminClient(t, "node-a"), x)
	eventually(t, 60*time.Second, "node-a -> "+x+" ping processed", func() bool { return inboxCount(t, xdb, id) == 1 })
	time.Sleep(3 * time.Second)
	mustf(t, inboxCount(t, xdb, id) == 1, "%s processed the ping %d times", x, inboxCount(t, xdb, id))
	after := started(t)
	for c, at := range before {
		mustf(t, after[c] == at, "%s restarted while %s joined", c, x)
	}

	adminPD(t, "/members/"+x+"/revoke", "")
	eventually(t, 60*time.Second, "to-"+x+" deleted on a, b, c", func() bool {
		for _, n := range extraNodes {
			if _, ok := consumers(t, natsHTTP[n])["to-"+x]; ok {
				return false
			}
		}
		return true
	})
	files := grpcFiles(x)
	tlsCfg, err := mtls.ClientConfig(files.Cert, files.Key, files.Root, "nats.node-a.saga")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, 30*time.Second, x+" refused by nats-a", func() bool {
		nc, err := nats.Connect(nodes["node-a"].nats, nats.Secure(tlsCfg), nats.Timeout(3*time.Second))
		if err == nil {
			nc.Close()
			return false
		}
		return strings.Contains(strings.ToLower(err.Error()), "authorization")
	})
	st := pingStatus(t, adminClient(t, "node-a"), x)
	mustf(t, st >= 400 && st < 500, "ping to revoked %s: status %d, want a refusal at emit", x, st)
	waitHealthy(t)
}

// M4. Without PD quorum, nodes keep exchanging messages from the cache.
func TestMembershipNoQuorum(t *testing.T) {
	ensurePDVoters(t)
	waitHealthy(t)
	docker(t, "stop", "saga-pd-b", "saga-pd-c")
	t.Cleanup(func() {
		docker(t, "start", "saga-pd-b", "saga-pd-c")
		pdLeader(t, 60*time.Second)
	})
	eventually(t, 30*time.Second, "node-a reports cluster.source = cache", func() bool { return clusterSource(t, "node-a") == "cache" })
	pingProcessed(t, "node-a", "node-b", db(t, "node-b"))
	pingProcessed(t, "node-b", "node-c", db(t, "node-c"))
}

// M5. A node restarted while its PD is down starts from the on-disk snapshot.
func TestMembershipRestartWithoutPD(t *testing.T) {
	ensurePDVoters(t)
	waitHealthy(t)
	docker(t, "stop", "saga-pd-a")
	t.Cleanup(func() {
		docker(t, "start", "saga-pd-a")
		pdLeader(t, 60*time.Second)
	})
	docker(t, "restart", "saga-node-a")
	eventually(t, 60*time.Second, "node-a back with cluster.source = cache", func() bool {
		h := healthz(t, "node-a")
		return h["status"] == "ok" && clusterSource(t, "node-a") == "cache"
	})
	pingProcessed(t, "node-a", "node-b", db(t, "node-b"))
	pingProcessed(t, "node-c", "node-a", db(t, "node-a"))
}

// M6. Decommissioning a node transfers its ownership once on every node.
func TestMembershipDecommission(t *testing.T) {
	waitHealthy(t)
	x := startExtra(t)
	eventually(t, 60*time.Second, "to-"+x+" on a, b, c", func() bool {
		for _, n := range extraNodes {
			if _, ok := consumers(t, natsHTTP[n])["to-"+x]; !ok {
				return false
			}
		}
		return true
	})
	adminPD(t, "/members/"+x+"/decommission", `{"new_owner":"node-a"}`)
	transfers := func(n string) int {
		return count(t, db(t, n), "SELECT count(*) FROM ownership_transfers WHERE from_node = $1 AND to_node = 'node-a'", x)
	}
	audits := func(n string) int {
		return count(t, db(t, n), "SELECT count(*) FROM audit_events WHERE action = 'transferred ownership' AND target LIKE '%' || $1 || '%'", x)
	}
	for _, n := range extraNodes {
		eventually(t, 60*time.Second, n+" applies the transfer from "+x, func() bool { return transfers(n) == 1 })
	}
	mustf(t, pdStatusOf(x) == "removed", "%s status = %s, want removed", x, pdStatusOf(x))
	time.Sleep(20 * time.Second)
	for _, n := range extraNodes {
		mustf(t, transfers(n) == 1 && audits(n) == 1, "%s: transfer recorded %d times, audited %d times", n, transfers(n), audits(n))
		_, ok := consumers(t, natsHTTP[n])["to-"+x]
		mustf(t, !ok, "%s still has to-%s", n, x)
	}
}

// M8. A member that goes down keeps its consumers; messages resume when it is back.
func TestMembershipDownAndBack(t *testing.T) {
	ensurePDVoters(t)
	waitHealthy(t)
	before := consumers(t, natsHTTP["node-a"])["to-node-c"]
	mustf(t, !before.IsZero(), "nats-a has no to-node-c")
	docker(t, "stop", "saga-pd-c")
	t.Cleanup(func() { docker(t, "start", "saga-pd-c") })
	a := db(t, "node-a")
	eventually(t, 90*time.Second, "node-c shown offline on node-a", func() bool {
		return count(t, a, "SELECT count(*) FROM peers WHERE node_id = 'node-c' AND status = 'offline' AND removed_at IS NULL") == 1
	})
	docker(t, "start", "saga-pd-c")
	eventually(t, 90*time.Second, "node-c online again on node-a", func() bool {
		return count(t, a, "SELECT count(*) FROM peers WHERE node_id = 'node-c' AND status = 'online'") == 1
	})
	pingProcessed(t, "node-a", "node-c", db(t, "node-c"))
	after := consumers(t, natsHTTP["node-a"])["to-node-c"]
	mustf(t, after.Equal(before), "to-node-c was recreated (%s -> %s)", before, after)
}
