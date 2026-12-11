package store

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/notifications"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// ListNotifications implements notifications.Repo.
func (s *Store) ListNotifications(ctx context.Context, tx domain.Tx, staffID uuid.UUID, limit int) ([]notifications.Notification, error) {
	rows, err := s.Q(tx).ListNotificationsFor(ctx, sqlc.ListNotificationsForParams{StaffID: staffID, Lim: int32(limit)})
	out := make([]notifications.Notification, len(rows))
	for i, n := range rows {
		out[i] = notifications.Notification{
			ID: n.ID, StaffID: fromPgUUID(n.StaffID), Kind: n.Kind, Title: n.Title, Body: n.Body,
			RunID: fromPgUUID(n.RunID), At: n.At, ReadAt: fromPgTime(n.ReadAt),
		}
		if n.Href != nil {
			out[i].Href = *n.Href
		}
	}
	return out, mapErr(err)
}

// InsertNotification implements notifications.Repo.
func (s *Store) InsertNotification(ctx context.Context, tx domain.Tx, n notifications.Notification) error {
	var href *string
	if n.Href != "" {
		href = &n.Href
	}
	return mapErr(s.Q(tx).InsertNotification(ctx, sqlc.InsertNotificationParams{
		ID: n.ID, StaffID: pgUUID(n.StaffID), Kind: n.Kind, Title: n.Title, Body: n.Body, Href: href,
		RunID: pgUUID(n.RunID), At: n.At, ReadAt: pgTime(n.ReadAt),
	}))
}

// MarkRead implements notifications.Repo.
func (s *Store) MarkRead(ctx context.Context, tx domain.Tx, staffID uuid.UUID, ids []uuid.UUID, now time.Time) (int, error) {
	if ids == nil {
		ids = []uuid.UUID{}
	}
	n, err := s.Q(tx).MarkNotificationsRead(ctx, sqlc.MarkNotificationsReadParams{StaffID: staffID, Ids: ids, ReadAt: at(now)})
	return int(n), mapErr(err)
}
