package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type BaseBackuper struct {
	Queue       Queue
	DatabaseURL string
	Host        string
	Port        string
	User        string
	Password    string
	Logger      *slog.Logger
	Now         func() time.Time

	mu sync.Mutex
}

func (b *BaseBackuper) startSegment(ctx context.Context) (string, error) {
	conn, err := pgx.Connect(ctx, b.DatabaseURL)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	var seg string
	err = conn.QueryRow(ctx, "SELECT pg_walfile_name(pg_current_wal_lsn())").Scan(&seg)
	return seg, err
}

func (b *BaseBackuper) Take(ctx context.Context) (string, error) {
	if !b.mu.TryLock() {
		return "", errors.New("a base backup is already running")
	}
	defer b.mu.Unlock()
	start, err := b.startSegment(ctx)
	if err != nil {
		return "", fmt.Errorf("start segment: %w", err)
	}
	name := BaseName(b.Now(), start)
	cmd := exec.CommandContext(ctx, "pg_basebackup", "-h", b.Host, "-p", b.Port, "-U", b.User,
		"-D", "-", "-F", "t", "-X", "fetch", "--checkpoint=fast", "--no-password")
	cmd.Env = append(os.Environ(), "PGPASSWORD="+b.Password)
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("pg_basebackup: %w", err)
	}
	perr := b.Queue.PushReader(out, name)
	if werr := cmd.Wait(); werr != nil {
		_ = os.Remove(b.Queue.incoming() + "/" + name)
		return "", fmt.Errorf("pg_basebackup: %w: %s", werr, stderr.String())
	}
	if perr != nil {
		return "", perr
	}
	b.Logger.Info("base backup queued", "name", name)
	return name, nil
}

func (b *BaseBackuper) Schedule(ctx context.Context, every time.Duration, latest func() *time.Time) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		last := latest()
		if last == nil || b.Now().Sub(*last) >= every {
			if _, err := b.Take(ctx); err != nil && ctx.Err() == nil {
				b.Logger.Warn("scheduled base backup failed", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type limitedBuffer struct{ b []byte }

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if len(l.b) < 4096 {
		l.b = append(l.b, p[:min(len(p), 4096-len(l.b))]...)
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string { return string(l.b) }

var _ io.Writer = (*limitedBuffer)(nil)
