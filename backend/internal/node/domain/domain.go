// Package domain holds the hospital domain model and the kit every module
// shares: errors, transactions, the clock, ids, the auditor and the actor of a
// request. Modules live in subpackages (domain/identity, domain/platform).
package domain

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Sentinel errors. The API maps each to one HTTP status and error code.
var (
	ErrNotFound             = errors.New("not found")
	ErrConflict             = errors.New("conflict")
	ErrForbidden            = errors.New("forbidden")
	ErrValidation           = errors.New("validation")
	ErrUnauthenticated      = errors.New("unauthenticated")
	ErrSecondFactorRequired = errors.New("second factor required")
	ErrTooManyRequests      = errors.New("too many requests")
	ErrNotAllowed           = errors.New("not allowed") // a well-formed request the rules refuse (400 invalid)
)

// ValidationError lists the invalid fields; errors.Is(err, ErrValidation) holds.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string { return "validation failed" }

// Is makes errors.Is(err, ErrValidation) true.
func (e *ValidationError) Is(target error) bool { return target == ErrValidation }

// Invalid returns a ValidationError for one field.
func Invalid(field, msg string) error {
	return &ValidationError{Fields: map[string]string{field: msg}}
}

// Tx is an open transaction. Only store knows what it holds; domain passes it
// back to the repositories and the auditor so every write shares it.
type Tx any

// TxRunner runs fn in one transaction: committed when fn returns nil, rolled
// back otherwise.
type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// Clock tells the time; tests inject a fixed one.
type Clock interface{ Now() time.Time }

// SystemClock is the real clock.
type SystemClock struct{}

// Now returns the current time.
func (SystemClock) Now() time.Time { return time.Now() }

// IDs makes new UUIDv7 ids; tests inject a predictable one.
type IDs interface{ New() uuid.UUID }

// AuditEntry is one row of the audit log, before it is chained.
type AuditEntry struct {
	ActorID    *uuid.UUID // nil = System
	ActorName  string
	Action     string // signed in, edited, deny, ...
	Target     string
	ObjectType string // optional
	ObjectID   *uuid.UUID
	At         time.Time
}

// Auditor appends one entry to the hash-chained audit log inside tx.
type Auditor interface {
	Record(ctx context.Context, tx Tx, e AuditEntry) error
}

// AuditHash is the chain rule: sha256(prev_hash || id|actor|action|target|node),
// where actor is the actor's id, or "system" when there is none.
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

// Actor is the signed-in staff member behind a request.
type Actor struct {
	StaffID      uuid.UUID
	Name         string
	Admin        bool
	SessionID    uuid.UUID
	SecondFactor bool
}

type actorKey struct{}

// WithActor returns ctx carrying a.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the actor of ctx, or ErrUnauthenticated when there is none.
func ActorFrom(ctx context.Context) (Actor, error) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	if !ok {
		return Actor{}, ErrUnauthenticated
	}
	return a, nil
}

// Entry returns an audit entry by this actor.
func (a Actor) Entry(at time.Time, action, target string) AuditEntry {
	id := a.StaffID
	return AuditEntry{ActorID: &id, ActorName: a.Name, Action: action, Target: target, At: at}
}
