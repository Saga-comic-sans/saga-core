package domain

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

const (
	EventNotification = "notification"
	EventPatient      = "patient"
	EventResource     = "resource"
	EventRequest      = "request"
	EventWorkflow     = "workflow"
	EventSync         = "sync"
)

type Event struct {
	Name    string
	ID      uuid.UUID
	StaffID *uuid.UUID
}

type Publisher interface {
	Publish(ctx context.Context, tx Tx, e Event) error
}

type EventStream interface {
	Subscribe(staffID uuid.UUID) (events <-chan Event, cancel func())
}

type OutboxEvent struct {
	ID          uuid.UUID
	Aggregate   string
	AggregateID uuid.UUID
	Version     int
	Type        string
	Data        any
	At          time.Time
}

type Outbox interface {
	Enqueue(ctx context.Context, tx Tx, e OutboxEvent) error
}

func HLC(t time.Time) int64 { return t.UnixMilli() << 16 }

type Notice struct {
	StaffID *uuid.UUID
	Kind    string
	Title   string
	Body    string
	Href    string
	RunID   *uuid.UUID
}

const (
	NoticeRequest = "request"
	NoticeAlert   = "alert"
	NoticeRecord  = "record"
	NoticeSync    = "sync"
	NoticeSystem  = "system"
)

type Notifier interface {
	Notify(ctx context.Context, tx Tx, n Notice) error
}

const EventTypePing = "ping"

type PeerEvent struct {
	Type        string
	Aggregate   string
	AggregateID uuid.UUID
	To          []string
	Data        any
}

type EmittedEvent struct {
	ID       uuid.UUID
	Subjects []string
}

type Emitter interface {
	Emit(ctx context.Context, tx Tx, e PeerEvent) (EmittedEvent, error)
}
