//go:build chaos

package chaos

import (
	"context"
	stdjson "encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.etcd.io/raft/v3/raftpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pdv1 "github.com/hikiuzrx/saga/gen/pd/v1"
	"github.com/hikiuzrx/saga/internal/pd/raftnode"
	"github.com/hikiuzrx/saga/internal/platform/mtls"
)

var pdPorts = map[string]struct{ http, grpc string }{
	"node-a": {"http://localhost:7081", "127.0.0.1:7001"},
	"node-b": {"http://localhost:7082", "127.0.0.1:7002"},
	"node-c": {"http://localhost:7083", "127.0.0.1:7003"},
}

type pdStatus struct {
	NodeID     string          `json:"node_id"`
	Role       string          `json:"role"`
	LeaderNode string          `json:"leader_node"`
	Term       uint64          `json:"term"`
	Applied    uint64          `json:"applied_index"`
	Reachable  map[string]bool `json:"peers_reachable"`
	Voters     []string        `json:"voters"`
}

func readPDStatus(node string) (pdStatus, error) {
	var st pdStatus
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(pdPorts[node].http + "/status")
	if err != nil {
		return st, err
	}
	defer res.Body.Close()
	return st, stdjson.NewDecoder(res.Body).Decode(&st)
}

func pdLeader(t *testing.T, within time.Duration, among ...string) string {
	t.Helper()
	if len(among) == 0 {
		among = []string{"node-a", "node-b", "node-c"}
		ensurePDVoters(t)
	}
	var leader string
	eventually(t, within, "one PD leader that the others agree on", func() bool {
		leader = ""
		for _, n := range among {
			st, err := readPDStatus(n)
			if err != nil {
				return false
			}
			if st.Role == "leader" {
				if leader != "" {
					return false
				}
				leader = n
			}
		}
		if leader == "" {
			return false
		}
		for _, n := range among {
			if st, err := readPDStatus(n); err != nil || st.LeaderNode != leader {
				return false
			}
		}
		return true
	})
	return leader
}

func files(node, svc string) (cert, key, root string) {
	d := filepath.Join(pki, node)
	return filepath.Join(d, svc+".chain.crt"), filepath.Join(d, svc+".key"), filepath.Join(pki, "root.crt")
}

func pdConn(t *testing.T, target, asNode, asSvc string) *grpc.ClientConn {
	t.Helper()
	cert, key, root := files(asNode, asSvc)
	cfg, err := mtls.ClientConfig(cert, key, root, "pd."+target+".saga")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient(pdPorts[target].grpc, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func pdAPI(t *testing.T, node string) pdv1.PDServiceClient {
	return pdv1.NewPDServiceClient(pdConn(t, node, node, "grpc"))
}

// 10. Three PDs over mTLS, one leader, every peer reachable.
func TestPDHealthy(t *testing.T) {
	pdLeader(t, 30*time.Second)
	eventually(t, 15*time.Second, "every PD reaches both peers", func() bool {
		for n := range pdPorts {
			st, err := readPDStatus(n)
			if err != nil {
				return false
			}
			for p, ok := range st.Reachable {
				if !ok {
					t.Logf("%s cannot reach %s", n, p)
					return false
				}
			}
		}
		return true
	})
}

// 11. Only a pd certificate from a member, sending as itself, may use the raft stream.
func TestPDRaftStreamIdentity(t *testing.T) {
	pdLeader(t, 30*time.Second)
	heartbeat := func(from, to string) []byte {
		b, err := proto.Marshal(&raftpb.Message{
			Type: raftpb.MessageType_MsgHeartbeat.Enum(),
			From: proto.Uint64(raftnode.RaftID(from)), To: proto.Uint64(raftnode.RaftID(to)),
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	try := func(asNode, asSvc, claimFrom string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stream, err := pdv1.NewRaftServiceClient(pdConn(t, "node-a", asNode, asSvc)).Stream(ctx)
		if err != nil {
			return err
		}
		if err := stream.Send(&pdv1.StreamRequest{Data: heartbeat(claimFrom, "node-a"), Last: true}); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		_, err = stream.Recv()
		return err
	}
	tests := []struct {
		name                     string
		asNode, asSvc, claimFrom string
		want                     codes.Code
		wantAnyError             bool
	}{
		{"grpc certificate", "node-b", "grpc", "node-b", codes.PermissionDenied, false},
		{"backup certificate", "node-b", "backup", "node-b", codes.OK, true},
		{"pd certificate claiming another node", "node-b", "pd", "node-c", codes.PermissionDenied, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := try(tt.asNode, tt.asSvc, tt.claimFrom)
			if err == nil {
				t.Fatal("the raft stream accepted it")
			}
			if tt.wantAnyError {
				return
			}
			if status.Code(err) != tt.want {
				t.Fatalf("err = %v, want %s", err, tt.want)
			}
		})
	}
	pdLeader(t, 15*time.Second)
}

// 12. Killing the leader during a write loop loses no acknowledged write.
func TestPDKillLeader(t *testing.T) {
	leader := pdLeader(t, 30*time.Second)
	clients := map[string]pdv1.PDServiceClient{}
	for n := range pdPorts {
		clients[n] = pdAPI(t, n)
	}
	run := fmt.Sprintf("kill-%d", time.Now().UnixNano())
	var mu sync.Mutex
	acked := map[string]string{}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for n, c := range clients {
		if n == leader {
			continue
		}
		wg.Add(1)
		go func(n string, c pdv1.PDServiceClient) {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				k, v := fmt.Sprintf("%s-%s-%d", run, n, i), fmt.Sprintf("v%d", i)
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_, err := c.SetConfig(ctx, &pdv1.SetConfigRequest{Key: k, Value: v})
				cancel()
				if err == nil {
					mu.Lock()
					acked[k] = v
					mu.Unlock()
				}
				time.Sleep(20 * time.Millisecond)
			}
		}(n, c)
	}
	time.Sleep(time.Second)
	docker(t, "kill", "saga-pd-"+leader[len("node-"):])
	t.Cleanup(func() { docker(t, "start", "saga-pd-"+leader[len("node-"):]) })
	var survivors []string
	for n := range clients {
		if n != leader {
			survivors = append(survivors, n)
		}
	}
	pdLeader(t, 15*time.Second, survivors...)
	time.Sleep(3 * time.Second)
	close(stop)
	wg.Wait()
	docker(t, "start", "saga-pd-"+leader[len("node-"):])
	pdLeader(t, 30*time.Second)

	mustf(t, len(acked) > 10, "only %d writes acknowledged", len(acked))
	for n, c := range clients {
		eventually(t, 30*time.Second, n+" has every acknowledged write (linearizable)", func() bool {
			for k, v := range acked {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				res, err := c.GetConfig(ctx, &pdv1.GetConfigRequest{Key: k, Consistency: pdv1.Consistency_CONSISTENCY_LINEARIZABLE})
				cancel()
				if err != nil || !res.GetFound() || res.GetValue() != v {
					return false
				}
			}
			return true
		})
	}
}

// 13. Cutting one pair link keeps a leader: the third node reaches both.
func TestPDCutLink(t *testing.T) {
	pdLeader(t, 30*time.Second)
	cutPD(t, "a", "b")
	linked := false
	t.Cleanup(func() {
		if !linked {
			linkPD(t, "a", "b")
		}
	})
	eventually(t, 20*time.Second, "node-a sees node-b's PD unreachable", func() bool {
		st, err := readPDStatus("node-a")
		return err == nil && !st.Reachable["node-b"]
	})
	eventually(t, 20*time.Second, "a majority agrees on one leader", func() bool {
		votes := map[string]int{}
		for n := range pdPorts {
			if st, err := readPDStatus(n); err == nil && st.LeaderNode != "" {
				votes[st.LeaderNode]++
			}
		}
		for _, v := range votes {
			if v >= 2 {
				return true
			}
		}
		return false
	})
	c := pdAPI(t, "node-c")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := c.SetConfig(ctx, &pdv1.SetConfigRequest{Key: "cut-link", Value: "ok"}); err != nil {
		t.Fatalf("write with one pair link cut: %v", err)
	}
	linkPD(t, "a", "b")
	linked = true
	eventually(t, 20*time.Second, "node-a reaches node-b's PD again", func() bool {
		st, err := readPDStatus("node-a")
		return err == nil && st.Reachable["node-b"]
	})
	pdLeader(t, 30*time.Second)
}

func cutPD(t *testing.T, a, b string) {
	t.Helper()
	cut(t, a, b)
	for _, h := range []string{a, b} {
		docker(t, "network", "disconnect", pairNetwork(a, b), "saga-pd-"+h)
	}
}

func linkPD(t *testing.T, a, b string) {
	t.Helper()
	link(t, a, b)
	for _, h := range []string{a, b} {
		docker(t, "network", "connect", "--alias", "pd.node-"+h+".saga", pairNetwork(a, b), "saga-pd-"+h)
	}
}
