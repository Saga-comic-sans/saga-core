package natsio

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func RenderUsers(self string, peers []string) []byte {
	peers = append([]string(nil), peers...)
	sort.Strings(peers)
	stream := StreamName(self)
	var b strings.Builder
	fmt.Fprintf(&b, "authorization {\n  users = [\n    { user: \"grpc.%s.saga\" }\n", self)
	for _, p := range peers {
		fmt.Fprintf(&b, `    {
      user: "grpc.%[1]s.saga"
      permissions: {
        publish: {
          allow: [
            "$JS.API.CONSUMER.INFO.%[2]s.to-%[1]s",
            "$JS.API.CONSUMER.MSG.NEXT.%[2]s.to-%[1]s",
            "$JS.ACK.%[2]s.to-%[1]s.>"
          ]
        }
        subscribe: { allow: ["_INBOX.>"] }
      }
    }
`, p, stream)
	}
	b.WriteString("  ]\n}\n")
	return []byte(b.String())
}

type UsersFile struct {
	Path string
	Self string
}

func (u UsersFile) Write(peers []string) (bool, error) {
	data := RenderUsers(u.Self, peers)
	if old, err := os.ReadFile(u.Path); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(u.Path), ".users-*.conf")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp.Name(), u.Path)
}
