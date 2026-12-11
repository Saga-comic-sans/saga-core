package config

import (
	"strings"
	"testing"
)

func TestLoadBackup(t *testing.T) {
	base := map[string]string{
		"NODE_ID": "node-a", "TLS_CERT_FILE": "c", "TLS_KEY_FILE": "k", "TLS_ROOT_FILE": "r", "AGE_RECIPIENT_FILE": "p",
		"DATABASE_URL": "postgres://saga:secret@postgres-a:5432/saga?sslmode=disable",
	}
	tests := []struct {
		name, wantErr string
		env           map[string]string
	}{
		{name: "defaults"},
		{name: "w above rf", env: map[string]string{"BACKUP_RF": "1", "BACKUP_WRITE_QUORUM": "2"}, wantErr: "BACKUP_WRITE_QUORUM"},
		{name: "no host", env: map[string]string{"DATABASE_URL": "postgres:///saga"}, wantErr: "DATABASE_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range base {
				t.Setenv(k, v)
			}
			for _, k := range []string{"BACKUP_RF", "BACKUP_WRITE_QUORUM", "PD_ADDR"} {
				t.Setenv(k, "")
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			c, err := LoadBackup()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.PGHost != "postgres-a" || c.PGPassword != "secret" || c.RF != 2 || c.PDAddr != "pd.node-a.saga:7000" {
				t.Fatalf("got %+v", c)
			}
		})
	}
}
