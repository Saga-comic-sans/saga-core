//go:build chaos

package chaos

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func recreateNode(t *testing.T, h string, env ...string) {
	t.Helper()
	cmd := exec.Command("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "up", "-d", "--no-deps", "--wait", "node-"+h)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("recreate node-%s: %v\n%s", h, err, out)
	}
}

func retentionOf(t *testing.T, node, peer string) map[string]any {
	r, _ := healthz(t, node)["retention"].(map[string]any)
	p, _ := r[peer].(map[string]any)
	return p
}

// 11. A send that nears MaxAge raises an alert; once it expires unconsumed it is marked for the sender.
func TestRetentionAlertAndExpiredSends(t *testing.T) {
	waitHealthy(t)
	recreateNode(t, "a", "STREAM_MAX_AGE=40s", "RETENTION_CHECK_INTERVAL=2s")
	t.Cleanup(func() {
		docker(t, "start", "saga-node-c")
		recreateNode(t, "a")
		waitHealthy(t)
	})
	waitHealthy(t)
	docker(t, "stop", "saga-node-c")
	id := ping(t, adminClient(t, "node-a"), "node-c")
	eventually(t, 60*time.Second, "retention alert for node-c on node-a", func() bool {
		alert, _ := retentionOf(t, "node-a", "node-c")["alert"].(bool)
		return alert
	})
	a := db(t, "node-a")
	eventually(t, 60*time.Second, "the ping marked expired for node-c", func() bool {
		return count(t, a, "SELECT count(*) FROM outbox_expired WHERE event_id = $1 AND peer = 'node-c'", id) == 1
	})
	exp, _ := retentionOf(t, "node-a", "node-c")["expired"].(float64)
	mustf(t, exp >= 1, "health does not report the expired send: %v", retentionOf(t, "node-a", "node-c"))
}
