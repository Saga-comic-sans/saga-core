package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const ListLimit = 50

const MaxMarkIDs = 100

type Notification struct {
	ID      uuid.UUID
	StaffID *uuid.UUID
	Kind    string
	Title   string
	Body    string
	Href    string
	RunID   *uuid.UUID
	At      time.Time
	ReadAt  *time.Time
}

func (n Notification) Read() bool { return n.ReadAt != nil }

type Repo interface {
	ListNotifications(ctx context.Context, tx domain.Tx, staffID uuid.UUID, limit int) ([]Notification, error)
	InsertNotification(ctx context.Context, tx domain.Tx, n Notification) error
	MarkRead(ctx context.Context, tx domain.Tx, staffID uuid.UUID, ids []uuid.UUID, at time.Time) (int, error)
	Preferences(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (identity.Preferences, error)
}

type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	pub   domain.Publisher
	clock domain.Clock
	ids   domain.IDs
}

var _ domain.Notifier = (*Service)(nil)

func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, pub domain.Publisher, clock domain.Clock, ids domain.IDs) *Service {
	return &Service{txr: txr, repo: repo, audit: audit, pub: pub, clock: clock, ids: ids}
}

var kinds = map[string]bool{
	domain.NoticeRequest: true, domain.NoticeAlert: true, domain.NoticeRecord: true, domain.NoticeSync: true, domain.NoticeSystem: true,
}

func (s *Service) Notify(ctx context.Context, tx domain.Tx, n domain.Notice) error {
	if !kinds[n.Kind] {
		return fmt.Errorf("notify: unknown kind %q", n.Kind)
	}
	if n.StaffID != nil && n.Kind != domain.NoticeAlert {
		p, err := s.repo.Preferences(ctx, tx, *n.StaffID)
		if errors.Is(err, domain.ErrNotFound) {
			p = identity.DefaultPreferences(*n.StaffID)
		} else if err != nil {
			return fmt.Errorf("notify preferences: %w", err)
		}
		if (n.Kind == domain.NoticeRecord && !p.NotifyRecords) || (n.Kind == domain.NoticeRequest && !p.NotifyRequests) {
			return nil
		}
	}
	row := Notification{
		ID: s.ids.New(), StaffID: n.StaffID, Kind: n.Kind, Title: n.Title, Body: n.Body, Href: n.Href,
		RunID: n.RunID, At: s.clock.Now(),
	}
	if err := s.repo.InsertNotification(ctx, tx, row); err != nil {
		return fmt.Errorf("notify: %w", err)
	}
	return s.pub.Publish(ctx, tx, domain.Event{Name: domain.EventNotification, ID: row.ID, StaffID: n.StaffID})
}

func (s *Service) List(ctx context.Context) ([]Notification, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.ListNotifications(ctx, nil, a.StaffID, ListLimit)
}

func (s *Service) MarkRead(ctx context.Context, ids []uuid.UUID) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	if len(ids) > MaxMarkIDs {
		return domain.Invalid("ids", fmt.Sprintf("Mark at most %d at a time", MaxMarkIDs))
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		n, err := s.repo.MarkRead(ctx, tx, a.StaffID, ids, now)
		if err != nil || n == 0 {
			return err
		}
		if err := s.audit.Record(ctx, tx, a.Entry(now, "read", fmt.Sprintf("%d notifications", n))); err != nil {
			return err
		}

		staff := a.StaffID
		return s.pub.Publish(ctx, tx, domain.Event{Name: domain.EventNotification, StaffID: &staff})
	})
}
