package notifications_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/internal/node/domain/notifications"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

type ids struct{}

func (ids) New() uuid.UUID { return uuid.New() }

type fake struct {
	prefs  map[uuid.UUID]identity.Preferences
	rows   []notifications.Notification
	events []domain.Event
	audits []domain.AuditEntry
	marked int
}

func (f *fake) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, "tx")
}
func (f *fake) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	f.audits = append(f.audits, e)
	return nil
}
func (f *fake) Publish(_ context.Context, _ domain.Tx, e domain.Event) error {
	f.events = append(f.events, e)
	return nil
}
func (f *fake) ListNotifications(context.Context, domain.Tx, uuid.UUID, int) ([]notifications.Notification, error) {
	return f.rows, nil
}
func (f *fake) InsertNotification(_ context.Context, _ domain.Tx, n notifications.Notification) error {
	f.rows = append(f.rows, n)
	return nil
}
func (f *fake) MarkRead(context.Context, domain.Tx, uuid.UUID, []uuid.UUID, time.Time) (int, error) {
	return f.marked, nil
}
func (f *fake) Preferences(_ context.Context, _ domain.Tx, id uuid.UUID) (identity.Preferences, error) {
	if p, ok := f.prefs[id]; ok {
		return p, nil
	}
	return identity.Preferences{}, domain.ErrNotFound
}

// A member with comment (record) notifications off gets no record notice; alerts still arrive.
func TestNotifyRespectsPreferences(t *testing.T) {
	t.Parallel()
	quiet, fresh := uuid.New(), uuid.New()
	off := identity.DefaultPreferences(quiet)
	off.NotifyRecords, off.NotifyRequests = false, false
	cases := []struct {
		name    string
		to      *uuid.UUID
		kind    string
		created bool
	}{
		{"mention, records off", &quiet, domain.NoticeRecord, false},
		{"request, requests off", &quiet, domain.NoticeRequest, false},
		{"alert, always on", &quiet, domain.NoticeAlert, true},
		{"mention, no preferences row", &fresh, domain.NoticeRecord, true},
		{"node-wide", nil, domain.NoticeRecord, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := &fake{prefs: map[uuid.UUID]identity.Preferences{quiet: off}}
			svc := notifications.NewService(f, f, f, f, clock{}, ids{})
			if err := svc.Notify(context.Background(), "tx", domain.Notice{StaffID: c.to, Kind: c.kind, Title: "t"}); err != nil {
				t.Fatal(err)
			}
			if got := len(f.rows) == 1; got != c.created {
				t.Fatalf("created = %t, want %t", got, c.created)
			}
			if c.created && (len(f.events) != 1 || f.events[0].Name != domain.EventNotification || f.events[0].StaffID != c.to) {
				t.Errorf("events = %+v, want one notification event for the recipient", f.events)
			}
		})
	}
	f := &fake{}
	if err := notifications.NewService(f, f, f, f, clock{}, ids{}).Notify(context.Background(), "tx", domain.Notice{Kind: "spam"}); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestMarkRead(t *testing.T) {
	t.Parallel()
	me := uuid.New()
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: me, Name: "Rania Djebbar"})
	f := &fake{marked: 3}
	svc := notifications.NewService(f, f, f, f, clock{}, ids{})
	if err := svc.MarkRead(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.audits) != 1 || len(f.events) != 1 || *f.events[0].StaffID != me {
		t.Errorf("audits %d events %+v", len(f.audits), f.events)
	}
	f.marked = 0
	if err := svc.MarkRead(ctx, nil); err != nil || len(f.audits) != 1 {
		t.Errorf("nothing to mark wrote an audit row: %v %d", err, len(f.audits))
	}
	if _, err := svc.List(context.Background()); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Errorf("no actor: %v", err)
	}
}

func TestMarkReadBounded(t *testing.T) {
	t.Parallel()
	ctx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New()})
	f := &fake{}
	many := make([]uuid.UUID, notifications.MaxMarkIDs+1)
	if err := notifications.NewService(f, f, f, f, clock{}, ids{}).MarkRead(ctx, many); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("err = %v, want validation", err)
	}
}
