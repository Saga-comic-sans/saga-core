package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParsePeers(t *testing.T) {
	t.Parallel()
	b := Peer{NodeID: "node-b", GRPCAddr: "grpc.node-b.saga:9090", NATSURL: "nats://nats.node-b.saga:4222"}
	c := Peer{NodeID: "node-c", GRPCAddr: "grpc.node-c.saga:9090", NATSURL: "tls://nats.node-c.saga:4222"}

	tests := []struct {
		name    string
		in      string
		want    []Peer
		wantErr string
	}{
		{name: "empty", in: "", want: nil},
		{name: "blank entries", in: " , ,", want: nil},
		{name: "one peer", in: "node-b=grpc.node-b.saga:9090|nats://nats.node-b.saga:4222", want: []Peer{b}},
		{
			name: "two peers with spaces",
			in:   " node-b = grpc.node-b.saga:9090 | nats://nats.node-b.saga:4222 , node-c=grpc.node-c.saga:9090|tls://nats.node-c.saga:4222",
			want: []Peer{b, c},
		},
		{name: "missing =", in: "node-b grpc.node-b.saga:9090|nats://x:4222", wantErr: "want <node>="},
		{name: "missing |", in: "node-b=grpc.node-b.saga:9090", wantErr: "want <node>="},
		{name: "bad node id", in: "Node_B=grpc.node-b.saga:9090|nats://x:4222", wantErr: "does not match"},
		{name: "self", in: "node-a=grpc.node-a.saga:9090|nats://x:4222", wantErr: "itself"},
		{
			name:    "duplicate",
			in:      "node-b=grpc.node-b.saga:9090|nats://x:4222,node-b=grpc.node-b.saga:9091|nats://y:4222",
			wantErr: "twice",
		},
		{name: "grpc without port", in: "node-b=grpc.node-b.saga|nats://x:4222", wantErr: "gRPC address"},
		{name: "grpc bad port", in: "node-b=grpc.node-b.saga:99999|nats://x:4222", wantErr: "invalid port"},
		{name: "grpc without host", in: "node-b=:9090|nats://x:4222", wantErr: "missing host"},
		{name: "nats wrong scheme", in: "node-b=grpc.node-b.saga:9090|http://x:4222", wantErr: "scheme"},
		{name: "nats without host", in: "node-b=grpc.node-b.saga:9090|nats://", wantErr: "missing host"},
		{name: "nats without port", in: "node-b=grpc.node-b.saga:9090|nats://x", wantErr: "NATS URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParsePeers(tt.in, "node-a")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadNode(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "NATS_URL": "nats://x:4222", "TLS_CERT_FILE": "c", "TLS_KEY_FILE": "k", "TLS_ROOT_FILE": "r"}
	tests := []struct {
		name      string
		env       map[string]string
		wantErr   string
		wantPD    string
		wantPeers int
	}{
		{name: "from pd", env: map[string]string{"NODE_ID": "node-a"}, wantPD: "pd.node-a.saga:7000"},
		{name: "static peers", env: map[string]string{"NODE_ID": "node-a", "PEERS_STATIC": "true", "PEERS": "node-b=grpc.node-b.saga:9090|nats://nats.node-b.saga:4222"}, wantPeers: 1},
		{name: "PEERS without the flag", env: map[string]string{"NODE_ID": "node-a", "PEERS": "node-b=grpc.node-b.saga:9090|nats://nats.node-b.saga:4222"}, wantErr: "PEERS_STATIC"},
		{name: "bad PD_ADDR", env: map[string]string{"NODE_ID": "node-a", "PD_ADDR": "pd"}, wantErr: "PD_ADDR"},
		{name: "missing NODE_ID", env: map[string]string{}, wantErr: "NODE_ID"},
		{name: "bad NODE_ID", env: map[string]string{"NODE_ID": "hospital_a"}, wantErr: "NODE_ID"},
		{name: "bad PEERS", env: map[string]string{"NODE_ID": "node-a", "PEERS_STATIC": "true", "PEERS": "node-a=x:1|nats://x:1"}, wantErr: "PEERS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range []string{"NODE_ID", "PEERS", "PEERS_STATIC", "PD_ADDR", "DATABASE_URL", "NATS_URL", "TLS_CERT_FILE", "TLS_KEY_FILE", "TLS_ROOT_FILE"} {
				t.Setenv(k, "")
			}
			for k, v := range base {
				t.Setenv(k, v)
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			c, err := LoadNode()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.NodeID != "node-a" || len(c.Peers) != tt.wantPeers || c.PDAddr != tt.wantPD {
				t.Fatalf("got %+v", c)
			}
		})
	}
}

func TestParseSeeds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in, wantErr string
		want              []Seed
	}{
		{name: "empty", in: ""},
		{name: "dns names", in: "pd.node-a.saga:7000, pd.node-b.saga:7000", want: []Seed{{"node-a", "pd.node-a.saga:7000"}, {"node-b", "pd.node-b.saga:7000"}}},
		{name: "node=addr", in: "node-c=10.0.0.3:7000", want: []Seed{{"node-c", "10.0.0.3:7000"}}},
		{name: "bare ip", in: "10.0.0.3:7000", wantErr: "pd.<node>.saga"},
		{name: "bad node", in: "Node=10.0.0.3:7000", wantErr: "does not match"},
		{name: "no port", in: "pd.node-a.saga", wantErr: "missing port"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSeeds(tt.in)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}
