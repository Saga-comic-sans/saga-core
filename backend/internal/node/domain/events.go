package domain

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Live-update event names, one per web app area. The web app refetches the
// matching queries when one arrives.
const (
	EventNotification = "notification"
	EventPatient      = "patient"
	EventResource     = "resource"
	EventRequest      = "request"
	EventSync         = "sync" // reconnected or unknown change: refetch everything
)

// Event tells open web tabs that something changed. StaffID limits it to one
// member (their own notification); nil reaches everyone on this node.
type Event struct {
	Name    string
	ID      uuid.UUID
	StaffID *uuid.UUID
}

// Publisher announces an event when tx commits (pg_notify inside tx), so a
// rolled-back write announces nothing.
type Publisher interface {
	Publish(ctx context.Context, tx Tx, e Event) error
}

// EventStream hands out the live events a member may see. The channel closes
// when the stream stops; cancel releases it.
type EventStream interface {
	Subscribe(staffID uuid.UUID) (events <-chan Event, cancel func())
}

// OutboxEvent is an event other hospitals must receive, written in the same
// transaction as the change and published by the relay.
type OutboxEvent struct {
	ID          uuid.UUID
	Aggregate   string // resource, patient, record, ...
	AggregateID uuid.UUID
	Version     int
	Type        string // resource.shared_changed, ...
	Data        any    // marshalled to JSON
	At          time.Time
}

// Outbox appends an event to the outbox inside tx.
type Outbox interface {
	Enqueue(ctx context.Context, tx Tx, e OutboxEvent) error
}

// HLC is the hybrid logical clock value stored with replicated rows and outbox
// events. Until internal/platform/hlc exists it is the physical part alone:
// Unix milliseconds shifted left 16 bits (the low bits are the logical counter,
// zero here), so values written now stay ordered below the real clock's.
func HLC(t time.Time) int64 { return t.UnixMilli() << 16 }

// Notice is an in-app notification to create. StaffID nil = everyone on this node.
type Notice struct {
	StaffID *uuid.UUID
	Kind    string // request, alert, record, sync, system
	Title   string
	Body    string
	Href    string
	RunID   *uuid.UUID
}

// Notification kinds.
const (
	NoticeRequest = "request"
	NoticeAlert   = "alert"
	NoticeRecord  = "record"
	NoticeSync    = "sync"
	NoticeSystem  = "system"
)

// Notifier creates notifications inside the caller's transaction, respecting
// the recipient's preferences (alerts are always created).
type Notifier interface {
	Notify(ctx context.Context, tx Tx, n Notice) error
}
