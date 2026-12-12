//go:build chaos

package chaos

import (
	stdjson "encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/backup"
)

var backupHTTP = map[string]string{"node-a": "http://localhost:9181", "node-b": "http://localhost:9182", "node-c": "http://localhost:9183"}

type backupHealthz struct {
	Backup struct {
		QueueSize int `json:"queue_size"`
		Replicas  map[string]struct {
			Lag int `json:"lag"`
		} `json:"replicas"`
	} `json:"backup"`
	Placement backup.Placement `json:"placement"`
}

func readBackupHealth(node string) (backupHealthz, error) {
	var h backupHealthz
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(backupHTTP[node] + "/healthz")
	if err != nil {
		return h, err
	}
	defer res.Body.Close()
	return h, stdjson.NewDecoder(res.Body).Decode(&h)
}

func sh(t *testing.T, container, script string) string {
	t.Helper()
	out, err := exec.Command("docker", "exec", container, "sh", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %s: %v\n%s", container, script, err, out)
	}
	return strings.TrimSpace(string(out))
}

func psql(t *testing.T, node, sql string) string {
	return sh(t, "saga-postgres-"+node[5:], "psql -U saga -d saga -tAc \""+sql+"\"")
}

func switchWAL(t *testing.T, node, marker string) string {
	t.Helper()
	psql(t, node, "CREATE TABLE IF NOT EXISTS backup_probe(x text)")
	psql(t, node, "INSERT INTO backup_probe VALUES ('"+marker+"')")
	seg := psql(t, node, "SELECT pg_walfile_name(pg_current_wal_lsn())")
	psql(t, node, "SELECT pg_switch_wal()")
	return seg
}

func archiver(t *testing.T, node string) (archived, failed int, last string) {
	out := psql(t, node, "SELECT archived_count || ' ' || failed_count || ' ' || coalesce(last_archived_wal, '') FROM pg_stat_archiver")
	_, _ = fmt.Sscanf(out, "%d %d %s", &archived, &failed, &last)
	return
}

func backupContainer(node string) string {
	if strings.HasPrefix(node, "node-x") {
		return "saga-extra-backup-1"
	}
	return "saga-backup-" + node[5:]
}

func heldWAL(t *testing.T, holder, owner string) []string {
	out, _ := exec.Command("docker", "exec", backupContainer(holder), "sh", "-c",
		"ls /var/lib/saga/backups/peers/"+owner+"/wal 2>/dev/null | grep '.age$' | sed 's/.age$//'").Output()
	var names []string
	for _, l := range strings.Fields(string(out)) {
		names = append(names, l)
	}
	return names
}

func heldCount(t *testing.T, holder, owner string) int {
	out, _ := exec.Command("docker", "exec", backupContainer(holder), "sh", "-c",
		"ls /var/lib/saga/backups/peers/"+owner+"/wal /var/lib/saga/backups/peers/"+owner+"/base 2>/dev/null | grep -c '.age$'").Output()
	var n int
	_, _ = fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &n)
	return n
}

func ownerReplicas(t *testing.T, owner string) []string {
	var h backupHealthz
	eventually(t, 60*time.Second, owner+" backup agent healthy", func() bool {
		var err error
		h, err = readBackupHealth(owner)
		return err == nil && len(h.Placement.Replicas) > 0
	})
	return h.Placement.Replicas
}

// B1. A WAL segment is archived, encrypted, signed and stored on RF=2 replicas that cannot read it.
func TestBackupArchivedEncrypted(t *testing.T) {
	waitHealthy(t)
	replicas := ownerReplicas(t, "node-a")
	mustf(t, len(replicas) == 2, "node-a replicas = %v, want 2", replicas)
	marker := fmt.Sprintf("backup-marker-%d", time.Now().UnixNano())
	seg := switchWAL(t, "node-a", marker)
	for _, r := range replicas {
		eventually(t, 90*time.Second, r+" stores "+seg, func() bool { return slices.Contains(heldWAL(t, r, "node-a"), seg) })
		c := backupContainer(r)
		f := "/var/lib/saga/backups/peers/node-a/wal/" + seg
		mustf(t, strings.HasPrefix(sh(t, c, "head -c 21 "+f+".age"), "age-encryption.org/v1"), "%s: not an age file", r)
		mustf(t, sh(t, c, "grep -c "+marker+" "+f+".age || true") == "0", "%s stores the plaintext marker", r)
		mustf(t, strings.Contains(sh(t, c, "cat "+f+".sig.json"), `"owner":"node-a"`), "%s: sidecar not signed for node-a", r)
		mustf(t, sh(t, c, "grep -rl AGE-SECRET-KEY /keys /var/lib/saga /certs 2>/dev/null || true") == "", "%s holds an age private key", r)
	}
}

// B3. With a replica down the owner keeps archiving; the replica catches up in order.
func TestBackupReplicaDownResumes(t *testing.T) {
	waitHealthy(t)
	r := ownerReplicas(t, "node-a")[0]
	_, failedBefore, _ := archiver(t, "node-a")
	docker(t, "stop", backupContainer(r))
	t.Cleanup(func() { docker(t, "start", backupContainer(r)) })
	var segs []string
	for i := 0; i < 3; i++ {
		segs = append(segs, switchWAL(t, "node-a", fmt.Sprintf("down-%d", i)))
	}
	eventually(t, 60*time.Second, "node-a reports lag for "+r, func() bool {
		h, err := readBackupHealth("node-a")
		return err == nil && h.Backup.Replicas[r].Lag >= 3
	})
	_, failedAfter, last := archiver(t, "node-a")
	mustf(t, failedAfter == failedBefore && last >= segs[2], "archiver failed %d -> %d, last %s", failedBefore, failedAfter, last)
	docker(t, "start", backupContainer(r))
	eventually(t, 90*time.Second, r+" caught up", func() bool {
		held := heldWAL(t, r, "node-a")
		for _, s := range segs {
			if !slices.Contains(held, s) {
				return false
			}
		}
		h, err := readBackupHealth("node-a")
		return err == nil && h.Backup.Replicas[r].Lag == 0
	})
}

// B10. archive_command never waits on the network: replicas unreachable, segments still archive.
func TestBackupArchiveNeverBlocks(t *testing.T) {
	waitHealthy(t)
	for _, r := range ownerReplicas(t, "node-a") {
		c := backupContainer(r)
		docker(t, "stop", c)
		t.Cleanup(func() { docker(t, "start", c) })
	}
	archivedBefore, failedBefore, _ := archiver(t, "node-a")
	start := time.Now()
	for i := 0; i < 5; i++ {
		switchWAL(t, "node-a", fmt.Sprintf("offline-%d", i))
	}
	eventually(t, 30*time.Second, "five segments archived with replicas down", func() bool {
		archived, _, _ := archiver(t, "node-a")
		return archived >= archivedBefore+5
	})
	_, failedAfter, _ := archiver(t, "node-a")
	mustf(t, failedAfter == failedBefore, "archive_command failed %d times with replicas down", failedAfter-failedBefore)
	mustf(t, time.Since(start) < 30*time.Second, "archiving took %s", time.Since(start))
}

// B7. A joining node that takes over a placement receives the owner's backups; the old replica releases its copy.
func TestBackupNewNodeTakesOver(t *testing.T) {
	waitHealthy(t)
	cands := []backup.Candidate{{NodeID: "node-a", City: "Algiers"}, {NodeID: "node-b", City: "Oran"}, {NodeID: "node-c", City: "Constantine"}}
	var id, owner string
	for i := 0; id == ""; i++ {
		x := fmt.Sprintf("node-x%d", (time.Now().UnixNano()+int64(i))%1_000_000_000)
		all := append(slices.Clone(cands), backup.Candidate{NodeID: x, City: "Tlemcen"})
		for _, o := range []string{"node-a", "node-b", "node-c"} {
			if slices.Contains(backup.Place(o, all, 2, true).Replicas, x) {
				id, owner = x, o
				break
			}
		}
	}
	before := ownerReplicas(t, owner)
	switchWAL(t, owner, "before-join")
	for _, r := range before {
		eventually(t, 90*time.Second, r+" holds "+owner+"'s backups", func() bool { return heldCount(t, r, owner) > 0 })
	}
	startExtraNamed(t, id)
	eventually(t, 90*time.Second, owner+" placement includes "+id, func() bool { return slices.Contains(ownerReplicas(t, owner), id) })
	after := ownerReplicas(t, owner)
	var released string
	for _, r := range before {
		if !slices.Contains(after, r) {
			released = r
		}
	}
	mustf(t, released != "", "no replica of %s was replaced: %v -> %v", owner, before, after)
	seg := switchWAL(t, owner, "after-join")
	eventually(t, 120*time.Second, id+" receives "+owner+"'s backups", func() bool { return slices.Contains(heldWAL(t, id, owner), seg) })
	eventually(t, 120*time.Second, released+" releases the files "+id+" confirmed", func() bool {
		mine := heldWAL(t, released, owner)
		for _, f := range heldWAL(t, id, owner) {
			if slices.Contains(mine, f) {
				return false
			}
		}
		return true
	})
	for _, r := range after {
		mustf(t, heldCount(t, r, owner) > 0, "%s holds nothing for %s after the handover", r, owner)
	}
}

func runScript(t *testing.T, script string, args ...string) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"deploy/recovery/" + script}, args...)...)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("%s: %v", script, err)
	}
}

// R12. Decommission drill: a node that holds backups is decommissioned; revocation, transfer and RF recover.
func TestDecommissionDrill(t *testing.T) {
	waitHealthy(t)
	cands := []backup.Candidate{{NodeID: "node-a", City: "Algiers"}, {NodeID: "node-b", City: "Oran"}, {NodeID: "node-c", City: "Constantine"}}
	var id, owner string
	for i := 0; id == ""; i++ {
		x := fmt.Sprintf("node-x%d", (time.Now().UnixNano()+int64(i))%1_000_000_000)
		all := append(slices.Clone(cands), backup.Candidate{NodeID: x, City: "Tlemcen"})
		for _, o := range []string{"node-a", "node-b", "node-c"} {
			if slices.Contains(backup.Place(o, all, 2, true).Replicas, x) {
				id, owner = x, o
				break
			}
		}
	}
	startExtraNamed(t, id)
	switchWAL(t, owner, "decommission-drill")
	eventually(t, 120*time.Second, id+" holds "+owner+"'s backups", func() bool { return heldCount(t, id, owner) > 0 })
	runScript(t, "drill-decommission.sh", id, "node-a")
}

// R10. PD quorum loss: two voters lost for good, recover from the third; nodes keep messaging from the cache.
func TestPDQuorumLossDrill(t *testing.T) {
	ensurePDVoters(t)
	waitHealthy(t)
	done := make(chan struct{})
	var pingErr error
	go func() {
		defer close(done)
		b := db(t, "node-b")
		for i := 0; i < 3; i++ {
			id := ping(t, adminClient(t, "node-a"), "node-b")
			deadline := time.Now().Add(30 * time.Second)
			for inboxCount(t, b, id) != 1 {
				if time.Now().After(deadline) {
					pingErr = fmt.Errorf("ping %s not delivered during the PD outage", id)
					return
				}
				time.Sleep(250 * time.Millisecond)
			}
			time.Sleep(5 * time.Second)
		}
	}()
	runScript(t, "drill-pd-quorum.sh", "node-a")
	<-done
	mustf(t, pingErr == nil, "%v", pingErr)
	pdLeader(t, 60*time.Second)
}

func restoreInto(t *testing.T, node, volume string, args ...string) string {
	t.Helper()
	h := node[5:]
	_ = exec.Command("docker", "volume", "rm", "-f", volume).Run()
	t.Cleanup(func() { _ = exec.Command("docker", "volume", "rm", "-f", volume).Run() })
	key, err := os.Open(filepath.Join(pki, "offline", "backup-"+node+".key"))
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	full := append([]string{"compose", "-f", "deploy/compose/docker-compose.yml", "run", "--rm", "--no-deps", "-T", "--entrypoint", "saga-restore",
		"-v", volume + ":/var/lib/postgresql/data"}, []string{}...)
	full = append(full, "-v", membersFile()+":/tmp/members.json:ro", "backup-"+h,
		"--node", node, "--cert", "/certs/backup.chain.crt", "--key", "/certs/backup.key", "--root", "/certs/root.crt", "--identity", "-")
	full = append(full, args...)
	cmd := exec.Command("docker", full...)
	cmd.Dir, cmd.Stdin = repoRoot, key
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saga-restore: %v\n%s", err, out)
	}
	return string(out)
}

func queryVolume(t *testing.T, volume, sql string) string {
	t.Helper()
	name := "saga-restore-check"
	_ = exec.Command("docker", "rm", "-f", name).Run()
	docker(t, "run", "-d", "--name", name, "-v", volume+":/var/lib/postgresql/data", "saga/backup:dev", "postgres")
	defer exec.Command("docker", "rm", "-f", name).Run()
	var out []byte
	eventually(t, 60*time.Second, "restored postgres answers", func() bool {
		var err error
		out, err = exec.Command("docker", "exec", name, "psql", "-U", "saga", "-d", "saga", "-tAc", sql).Output()
		return err == nil
	})
	return strings.TrimSpace(string(out))
}

func backupSafe(t *testing.T, node string) {
	t.Helper()
	time.Sleep(3 * time.Second)
	eventually(t, 120*time.Second, node+" backups safe", func() bool {
		h, err := readBackupHealth(node)
		return err == nil && h.Backup.QueueSize == 0
	})
}

// R6 + R7. Restore with PD unreachable (member list file) and point-in-time restore.
func TestRestoreFallbackAndPointInTime(t *testing.T) {
	waitHealthy(t)
	psql(t, "node-c", "CREATE TABLE IF NOT EXISTS pitr(id int, phase text)")
	psql(t, "node-c", "TRUNCATE pitr; INSERT INTO pitr SELECT g, 'before' FROM generate_series(1, 50) g")
	target := psql(t, "node-c", "SELECT to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') || '+00'")
	time.Sleep(2 * time.Second)
	psql(t, "node-c", "INSERT INTO pitr SELECT g, 'after' FROM generate_series(51, 80) g")
	psql(t, "node-c", "SELECT pg_switch_wal()")
	backupSafe(t, "node-c")

	res, err := http.Get("http://localhost:7083/members")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if err := os.WriteFile(membersFile(), b, 0o644); err != nil {
		t.Fatal(err)
	}
	out := restoreInto(t, "node-c", "saga-restore-fallback", "--pd", "http://pd.unreachable.invalid:7080", "--members", "/tmp/members.json")
	mustf(t, strings.Contains(out, `"members_from":"file"`), "placement did not come from the member file:\n%s", out)
	mustf(t, queryVolume(t, "saga-restore-fallback", "SELECT count(*) FROM pitr") == "80", "fallback restore lost rows")

	restoreInto(t, "node-c", "saga-restore-pitr", "--pd", "http://pd.node-c.saga:7080", "--target-time", target)
	got := queryVolume(t, "saga-restore-pitr", "SELECT phase || ':' || count(*) FROM pitr GROUP BY phase ORDER BY phase")
	mustf(t, got == "before:50", "point-in-time restore to %s gave %q, want only the 50 rows written before", target, got)
}

func membersFile() string {
	p, _ := filepath.Abs(filepath.Join(repoRoot, "backend", "bin", "saga-members.json"))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	return p
}

// R2 + R9. Restore drill: destroy node-b, revoke and re-admit it, PD rejoins with Postgres stopped and
// knows the placement, restore, compare data, ping from node-a.
func TestRestoreDrill(t *testing.T) {
	ensurePDVoters(t)
	waitHealthy(t)
	runScript(t, "drill-restore.sh", "node-b")
	waitHealthy(t)
}
