//go:build chaos

package chaos

import (
	"crypto/tls"
	"crypto/x509"
	stdjson "encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var pdAdminPorts = map[string]string{"node-a": "localhost:7441", "node-b": "localhost:7442", "node-c": "localhost:7443"}

type pdMember struct {
	NodeID string `json:"node_id"`
	Status string `json:"status"`
	Voter  bool   `json:"voter"`
}

func readPDMembers(node string) ([]pdMember, error) {
	var out struct {
		Members []pdMember `json:"members"`
	}
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(pdPorts[node].http + "/members")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return out.Members, stdjson.NewDecoder(res.Body).Decode(&out)
}

func pdAdmin(t *testing.T, node string) *http.Client {
	t.Helper()
	dir := filepath.Join(pki, "offline", "admin")
	crt, key := filepath.Join(dir, "chaos.crt"), filepath.Join(dir, "chaos.key")
	if _, err := os.Stat(crt); err != nil {
		out, err := exec.Command(filepath.Join(pki, "..", "pki.sh"), "--node-dir", pki, "new-admin", "chaos").CombinedOutput()
		if err != nil {
			t.Fatalf("pki.sh new-admin chaos: %v\n%s", err, out)
		}
	}
	kp, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		t.Fatal(err)
	}
	rootPEM, err := os.ReadFile(filepath.Join(pki, "root.crt"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(rootPEM)
	cfg := &tls.Config{Certificates: []tls.Certificate{kp}, RootCAs: pool, ServerName: "pd." + node + ".saga", MinVersion: tls.VersionTLS13}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 20 * time.Second}
}

func revokeStaleExtras(t *testing.T) {
	t.Helper()
	ms, err := readPDMembers("node-a")
	if err != nil {
		return
	}
	for _, m := range ms {
		if m.Status == "approved" && strings.HasPrefix(m.NodeID, "node-x") {
			res, err := pdAdmin(t, "node-a").Post("https://"+pdAdminPorts["node-a"]+"/members/"+m.NodeID+"/revoke", "application/json", nil)
			if err == nil {
				res.Body.Close()
				t.Logf("revoked %s, left approved by an earlier run", m.NodeID)
			}
		}
	}
}

func ensurePDVoters(t *testing.T) {
	t.Helper()
	revokeStaleExtras(t)
	var ms []pdMember
	eventually(t, 2*time.Minute, "node-b and node-c joined the PD cluster", func() bool {
		var err error
		ms, err = readPDMembers("node-a")
		approved := 0
		for _, m := range ms {
			if m.Status == "approved" {
				approved++
			}
		}
		return err == nil && approved >= 3
	})
	var learners []string
	for _, m := range ms {
		if m.Status == "approved" && !m.Voter && (m.NodeID == "node-a" || m.NodeID == "node-b" || m.NodeID == "node-c") {
			learners = append(learners, m.NodeID)
		}
	}
	if len(learners) == 0 {
		return
	}
	path := "/members/" + learners[0] + "/promote"
	if len(learners) > 1 {
		path += "?with=" + strings.Join(learners[1:], ",")
	}
	res, err := pdAdmin(t, "node-a").Post("https://"+pdAdminPorts["node-a"]+path, "application/json", nil)
	if err != nil {
		t.Fatalf("promote %v: %v", learners, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("promote %v: %d %s", learners, res.StatusCode, b)
	}
	eventually(t, 60*time.Second, "node-a, node-b and node-c are voters", func() bool {
		st, err := readPDStatus("node-a")
		return err == nil && len(st.Voters) >= 3
	})
}
