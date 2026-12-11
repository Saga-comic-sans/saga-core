package domain

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

var (
	ErrNotFound             = errors.New("not found")
	ErrConflict             = errors.New("conflict")
	ErrForbidden            = errors.New("forbidden")
	ErrValidation           = errors.New("validation")
	ErrUnauthenticated      = errors.New("unauthenticated")
	ErrSecondFactorRequired = errors.New("second factor required")
	ErrTooManyRequests      = errors.New("too many requests")
	ErrNotAllowed           = errors.New("not allowed")
)

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string { return "validation failed" }

func (e *ValidationError) Is(target error) bool { return target == ErrValidation }

func Invalid(field, msg string) error {
	return &ValidationError{Fields: map[string]string{field: msg}}
}

type Tx any

type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

type Clock interface{ Now() time.Time }

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

type IDs interface{ New() uuid.UUID }

type AuditEntry struct {
	ActorID    *uuid.UUID
	ActorName  string
	Action     string
	Target     string
	ObjectType string
	ObjectID   *uuid.UUID
	At         time.Time
}

type Auditor interface {
	Record(ctx context.Context, tx Tx, e AuditEntry) error
}

func AuditHash(prev []byte, id uuid.UUID, actorID *uuid.UUID, action, target, node string) []byte {
	actor := "system"
	if actorID != nil {
		actor = actorID.String()
	}
	h := sha256.New()
	h.Write(prev)
	h.Write([]byte(id.String() + "|" + actor + "|" + action + "|" + target + "|" + node))
	return h.Sum(nil)
}

type Actor struct {
	StaffID      uuid.UUID
	Name         string
	Admin        bool
	SessionID    uuid.UUID
	SecondFactor bool
}

type actorKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

func ActorFrom(ctx context.Context) (Actor, error) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	if !ok {
		return Actor{}, ErrUnauthenticated
	}
	return a, nil
}

func (a Actor) Entry(at time.Time, action, target string) AuditEntry {
	id := a.StaffID
	return AuditEntry{ActorID: &id, ActorName: a.Name, Action: action, Target: target, At: at}
}
