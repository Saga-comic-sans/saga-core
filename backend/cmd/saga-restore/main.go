package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	"github.com/hikiuzrx/saga/internal/backup"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
	"github.com/hikiuzrx/saga/pkg/json"
)

type member struct {
	NodeID     string `json:"node_id"`
	BackupAddr string `json:"backup_addr"`
	Status     string `json:"status"`
	Profile    struct {
		City string `json:"city"`
	} `json:"profile"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "saga-restore:", err)
		os.Exit(1)
	}
}

func run() error {
	node := flag.String("node", os.Getenv("NODE_ID"), "node to restore")
	cert := flag.String("cert", os.Getenv("TLS_CERT_FILE"), "the node's backup certificate chain")
	key := flag.String("key", os.Getenv("TLS_KEY_FILE"), "the node's backup key")
	root := flag.String("root", os.Getenv("TLS_ROOT_FILE"), "root certificate")
	pd := flag.String("pd", "", "local PD status URL, e.g. http://pd.node-b.saga:7080")
	membersFile := flag.String("members", "", "member list JSON used when PD is unreachable")
	rf := flag.Int("rf", 2, "replication factor for the fallback placement")
	identityFile := flag.String("identity", "-", "age private key file, - for stdin")
	pgdata := flag.String("pgdata", "/var/lib/postgresql/data", "empty Postgres data directory to restore into")
	work := flag.String("work", "/var/lib/saga/restore", "directory for fetched files")
	target := flag.String("target-time", "", "recovery_target_time, e.g. 2026-12-11 20:30:00+00")
	dry := flag.Bool("dry-run", false, "verify and report the chain without restoring")
	flag.Parse()
	if *node == "" || *cert == "" || *key == "" || *root == "" {
		return errors.New("need --node, --cert, --key and --root")
	}
	ctx := context.Background()
	roots, err := mtls.LoadRoots(*root)
	if err != nil {
		return err
	}
	members, source, err := loadMembers(*node, *pd, *membersFile)
	if err != nil {
		return err
	}
	var cands []backup.Candidate
	addrs := map[string]string{}
	for _, m := range members {
		if m.Status == "approved" {
			cands = append(cands, backup.Candidate{NodeID: m.NodeID, City: m.Profile.City})
			addrs[m.NodeID] = m.BackupAddr
		}
	}
	place := backup.Place(*node, cands, *rf, true)
	dialer := &backup.GRPCDialer{TLS: backup.TLSFiles{Cert: *cert, Key: *key, Root: *root}, Addr: func(n string) string { return addrs[n] }}
	defer dialer.Close()
	var sources []backup.Source
	clients := map[string]backupv1.BackupServiceClient{}
	for _, r := range place.Replicas {
		c, err := dialer.Client(r)
		if err != nil {
			continue
		}
		sources = append(sources, backup.Source{Node: r, Client: c})
		clients[r] = c
	}
	plan, err := backup.PlanRestore(ctx, *node, sources)
	report := map[string]any{"members_from": source, "replicas": place.Replicas, "plan": plan, "dry_run": *dry}
	if err != nil {
		printJSON(report)
		return err
	}
	if *dry {
		printJSON(report)
		return nil
	}
	identity, err := readIdentity(*identityFile)
	if err != nil {
		return err
	}
	if err := backup.Materialize(ctx, plan, clients, roots, identity, *work); err != nil {
		return err
	}
	if err := os.Chmod(*pgdata, 0o700); err != nil {
		return err
	}
	if err := untar(filepath.Join(*work, "base.tar"), *pgdata); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(*work, "base.tar"))
	if err := recoveryConfig(*pgdata, filepath.Join(*work, "wal"), *target); err != nil {
		return err
	}
	last, err := recoverPostgres(*pgdata)
	report["last_transaction"] = last
	printJSON(report)
	return err
}

func loadMembers(node, pdURL, file string) ([]member, string, error) {
	var lastErr error
	if pdURL != "" {
		c := http.Client{Timeout: 5 * time.Second}
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			ms, err := fetchMembers(&c, strings.TrimSuffix(pdURL, "/")+"/members")
			if err == nil && slices.ContainsFunc(ms, func(m member) bool { return m.NodeID == node }) {
				return ms, "pd", nil
			}
			if err == nil {
				err = fmt.Errorf("%s does not list %s yet", pdURL, node)
			}
			lastErr = err
			time.Sleep(2 * time.Second)
		}
	}
	if file == "" {
		return nil, "", fmt.Errorf("pd unreachable (%v) and no --members file", lastErr)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, "", err
	}
	var body struct {
		Members []member `json:"members"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		return nil, "", fmt.Errorf("%s: %w", file, err)
	}
	return body.Members, "file", nil
}

func fetchMembers(c *http.Client, url string) ([]member, error) {
	res, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var body struct {
		Members []member `json:"members"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		return nil, err
	}
	return body.Members, nil
}

func readIdentity(path string) (age.Identity, error) {
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	defer clear(b)
	ids, err := age.ParseIdentities(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if len(ids) != 1 {
		return nil, fmt.Errorf("want one age identity, found %d", len(ids))
	}
	return ids[0], nil
}

func untar(file, dst string) error {
	entries, _ := os.ReadDir(dst)
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty", dst)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		p := filepath.Join(dst, filepath.Clean("/"+h.Name))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				return err
			}
			out, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		}
	}
}

func recoveryConfig(pgdata, walDir, target string) error {
	conf := fmt.Sprintf("restore_command = 'cp %s/%%f %%p'\nrecovery_target_action = 'promote'\narchive_mode = 'off'\n", walDir)
	if target != "" {
		conf += fmt.Sprintf("recovery_target_time = '%s'\n", strings.ReplaceAll(target, "'", ""))
	}
	f, err := os.OpenFile(filepath.Join(pgdata, "postgresql.auto.conf"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(conf); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(pgdata, "recovery.signal"), nil, 0o600)
}

func recoverPostgres(pgdata string) (string, error) {
	logFile := filepath.Join(filepath.Dir(pgdata), "restore.log")
	if out, err := exec.Command("pg_ctl", "-D", pgdata, "-l", logFile, "-w", "-t", "600", "start").CombinedOutput(); err != nil {
		return "", fmt.Errorf("pg_ctl start: %v: %s", err, out)
	}
	deadline := time.Now().Add(30 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(pgdata, "recovery.signal")); errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(time.Second)
	}
	_, _ = exec.Command("pg_ctl", "-D", pgdata, "-w", "stop").CombinedOutput()
	b, _ := os.ReadFile(logFile)
	last := ""
	for _, line := range strings.Split(string(b), "\n") {
		if i := strings.Index(line, "last completed transaction was at log time "); i >= 0 {
			last = line[i+len("last completed transaction was at log time "):]
		}
	}
	auto := filepath.Join(pgdata, "postgresql.auto.conf")
	if b, err := os.ReadFile(auto); err == nil {
		var keep []string
		for _, l := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(l, "restore_command") && !strings.HasPrefix(l, "recovery_target") && !strings.HasPrefix(l, "archive_mode") {
				keep = append(keep, l)
			}
		}
		_ = os.WriteFile(auto, []byte(strings.Join(keep, "\n")), 0o600)
	}
	return last, nil
}

func printJSON(v any) {
	b, _ := json.Marshal(v)
	fmt.Println(string(b))
}
