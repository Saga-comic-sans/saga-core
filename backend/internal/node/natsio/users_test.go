package natsio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderUsers(t *testing.T) {
	got := string(RenderUsers("node-a", []string{"node-c", "node-b"}))
	for _, want := range []string{
		`{ user: "grpc.node-a.saga" }`,
		`user: "grpc.node-b.saga"`,
		`"$JS.API.CONSUMER.INFO.OUT_NODE_A.to-node-b"`,
		`"$JS.API.CONSUMER.MSG.NEXT.OUT_NODE_A.to-node-c"`,
		`"$JS.ACK.OUT_NODE_A.to-node-c.>"`,
		`subscribe: { allow: ["_INBOX.>"] }`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Index(got, "grpc.node-b.saga") > strings.Index(got, "grpc.node-c.saga") {
		t.Error("peers are not sorted")
	}
	if n := strings.Count(got, "publish:"); n != 2 {
		t.Errorf("%d permission blocks, want 2 (the node's own user has full access)", n)
	}
}

func TestUsersFileWritesOnlyOnChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.conf")
	u := UsersFile{Path: path, Self: "node-a"}
	for i, tc := range []struct {
		peers []string
		want  bool
	}{{[]string{"node-b"}, true}, {[]string{"node-b"}, false}, {[]string{"node-b", "node-c"}, true}, {nil, true}} {
		got, err := u.Write(tc.peers)
		if err != nil || got != tc.want {
			t.Fatalf("write %d %v: changed=%v err=%v, want %v", i, tc.peers, got, err, tc.want)
		}
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "node-b") {
		t.Fatal("removed peer still in the users file")
	}
}
