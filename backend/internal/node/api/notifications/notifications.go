// Package notifications serves the notification list and read marks.
package notifications

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/notifications"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Notifications implements the notifications part of gen.StrictServerInterface.
type Notifications struct{ svc *notifications.Service }

// New returns the notifications handler.
func New(svc *notifications.Service) *Notifications { return &Notifications{svc: svc} }

// ListNotifications implements gen.StrictServerInterface.
func (h *Notifications) ListNotifications(ctx context.Context, _ gen.ListNotificationsRequestObject) (gen.ListNotificationsResponseObject, error) {
	list, err := h.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListNotifications200JSONResponse, len(list))
	for i, n := range list {
		out[i] = gen.Notification{
			Id: n.ID.String(), Kind: gen.NotificationKind(n.Kind), Title: n.Title, Body: n.Body, At: n.At, Read: n.Read(),
		}
		if n.Href != "" {
			href := n.Href
			out[i].Href = &href
		}
	}
	return out, nil
}

// MarkNotificationsRead implements gen.StrictServerInterface.
func (h *Notifications) MarkNotificationsRead(ctx context.Context, req gen.MarkNotificationsReadRequestObject) (gen.MarkNotificationsReadResponseObject, error) {
	var ids []uuid.UUID
	if req.Body.Ids != nil {
		for _, s := range *req.Body.Ids {
			id, err := uuid.Parse(s)
			if err != nil {
				return nil, domain.Invalid("ids", "Use notification ids")
			}
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			return gen.MarkNotificationsRead204Response{}, nil // an empty list marks nothing
		}
	}
	if err := h.svc.MarkRead(ctx, ids); err != nil {
		return nil, err
	}
	return gen.MarkNotificationsRead204Response{}, nil
}
