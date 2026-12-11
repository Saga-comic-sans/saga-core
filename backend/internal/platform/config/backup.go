package config

import (
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/hikiuzrx/saga/pkg/env"
)

type Backup struct {
	NodeID        string
	Dir           string
	Addr          string
	HTTPAddr      string
	AdminAddr     string
	LogLevel      string
	TLSCertFile   string
	TLSKeyFile    string
	TLSRootFile   string
	AgeRecipient  string
	PDAddr        string
	ClusterCache  string
	DatabaseURL   string
	PGHost        string
	PGPort        string
	PGUser        string
	PGPassword    string
	BaseEvery     time.Duration
	RF            int
	W             int
	KeepBase      int
	DownGrace     time.Duration
	QuotaBytes    int64
	Diverse       bool
	ConfigRefresh time.Duration
}

func BackupDir() string {
	var r env.Reader
	return r.String("BACKUP_DIR", "/var/lib/saga/backups")
}

func LoadBackup() (Backup, error) {
	var r env.Reader
	c := Backup{
		NodeID:        r.Required("NODE_ID"),
		Dir:           r.String("BACKUP_DIR", "/var/lib/saga/backups"),
		Addr:          r.String("BACKUP_ADDR", ":9443"),
		HTTPAddr:      r.String("HTTP_ADDR", ":9080"),
		AdminAddr:     r.String("ADMIN_ADDR", ":9444"),
		LogLevel:      r.String("LOG_LEVEL", "info"),
		TLSCertFile:   r.Required("TLS_CERT_FILE"),
		TLSKeyFile:    r.Required("TLS_KEY_FILE"),
		TLSRootFile:   r.Required("TLS_ROOT_FILE"),
		AgeRecipient:  r.Required("AGE_RECIPIENT_FILE"),
		PDAddr:        r.String("PD_ADDR", ""),
		DatabaseURL:   r.Required("DATABASE_URL"),
		BaseEvery:     r.Duration("BASE_BACKUP_EVERY", 24*time.Hour),
		RF:            r.Int("BACKUP_RF", 2),
		W:             r.Int("BACKUP_WRITE_QUORUM", 1),
		KeepBase:      r.Int("BACKUP_KEEP_BASE", 3),
		DownGrace:     r.Duration("BACKUP_DOWN_GRACE", 24*time.Hour),
		QuotaBytes:    int64(r.Int("BACKUP_QUOTA_BYTES", 0)),
		Diverse:       r.Bool("BACKUP_DIVERSE", true),
		ConfigRefresh: r.Duration("BACKUP_CONFIG_REFRESH", 30*time.Second),
	}
	c.ClusterCache = r.String("CLUSTER_CACHE", c.Dir+"/state/members.json")
	if err := r.Err(); err != nil {
		return Backup{}, fmt.Errorf("backup config: %w", err)
	}
	if !nodeIDPattern.MatchString(c.NodeID) {
		return Backup{}, fmt.Errorf("backup config: NODE_ID %q does not match %s", c.NodeID, nodeIDPattern)
	}
	if c.RF < 1 || c.W < 1 || c.W > c.RF || c.KeepBase < 1 || c.QuotaBytes < 0 || c.BaseEvery <= 0 {
		return Backup{}, errors.New("backup config: need BACKUP_RF >= 1, 1 <= BACKUP_WRITE_QUORUM <= BACKUP_RF, BACKUP_KEEP_BASE >= 1, BASE_BACKUP_EVERY > 0")
	}
	if c.PDAddr == "" {
		c.PDAddr = "pd." + c.NodeID + ".saga:7000"
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || u.Hostname() == "" {
		return Backup{}, fmt.Errorf("backup config: DATABASE_URL must be a postgres URL with a host")
	}
	c.PGHost, c.PGPort, c.PGUser = u.Hostname(), u.Port(), u.User.Username()
	c.PGPassword, _ = u.User.Password()
	if c.PGPort == "" {
		c.PGPort = "5432"
	}
	return c, nil
}
