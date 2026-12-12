package backupstatus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain/backups"
)

const timeout = 2 * time.Second

type Client struct {
	PDURL    string
	AgentURL string
	HTTP     *http.Client
}

func New(node string) *Client {
	return &Client{
		PDURL:    "http://pd." + node + ".saga:7080",
		AgentURL: "http://backup." + node + ".saga:9080",
		HTTP:     &http.Client{Timeout: timeout},
	}
}

type pdReport struct {
	Replicas       []string          `json:"replicas"`
	LatestBase     string            `json:"latest_base"`
	LatestBaseUnix int64             `json:"latest_base_unix_ms"`
	SafeWAL        map[string]string `json:"safe_wal"`
}

func (c *Client) Backups(ctx context.Context) ([]backups.MeshEntry, error) {
	var body struct {
		Backups map[string]pdReport `json:"backups"`
	}
	if err := c.get(ctx, c.PDURL+"/backups", &body); err != nil {
		return nil, err
	}
	out := make([]backups.MeshEntry, 0, len(body.Backups))
	for node, r := range body.Backups {
		e := backups.MeshEntry{Node: node, LatestBase: r.LatestBase}
		if r.LatestBaseUnix > 0 {
			t := time.UnixMilli(r.LatestBaseUnix).UTC()
			e.LatestBaseAt = &t
		}
		for _, rep := range r.Replicas {
			e.Replicas = append(e.Replicas, backups.MeshReplica{Node: rep, SafeWAL: r.SafeWAL[rep]})
		}
		out = append(out, e)
	}
	return out, nil
}

type agentHealth struct {
	Backup struct {
		QueueSize        int                          `json:"queue_size"`
		OldestUnsafeAge  float64                      `json:"oldest_unsafe_age_seconds"`
		LastBaseBackupAt *time.Time                   `json:"last_base_backup_at"`
		Replicas         map[string]struct{ Lag int } `json:"replicas"`
		UnderReplicated  bool                         `json:"under_replicated"`
	} `json:"backup"`
}

func (c *Client) Status(ctx context.Context) (backups.AgentStatus, error) {
	var h agentHealth
	if err := c.get(ctx, c.AgentURL+"/healthz", &h); err != nil {
		return backups.AgentStatus{}, err
	}
	out := backups.AgentStatus{
		QueueSize: h.Backup.QueueSize, OldestUnsafeAgeSeconds: h.Backup.OldestUnsafeAge,
		UnderReplicated: h.Backup.UnderReplicated, LastBaseBackupAt: h.Backup.LastBaseBackupAt,
	}
	for node, r := range h.Backup.Replicas {
		out.Replicas = append(out.Replicas, backups.Replica{Node: node, Lag: r.Lag})
	}
	sort.Slice(out.Replicas, func(i, j int) bool { return out.Replicas[i].Node < out.Replicas[j].Node })
	return out, nil
}

func (c *Client) get(ctx context.Context, url string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode != http.StatusServiceUnavailable {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(into)
}
