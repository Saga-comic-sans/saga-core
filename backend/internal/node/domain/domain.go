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
	DepartmentID string
	Grants       []Grant
}

// Grant is one permission of a role (FR-ADM-006): an action on an object type within a scope.
// Scopes widen: department (the actor's own) < hospital (any department of this node) < network (also other hospitals).
type Grant struct {
	Action, ObjectType, Scope string
}

var scopeRank = map[string]int{"department": 1, "hospital": 2, "network": 3}

// Holds reports whether any grant of the actor allows action on objectType, whatever its scope.
func (a Actor) Holds(action, objectType string) bool {
	for _, g := range a.Grants {
		if g.Action == action && g.ObjectType == objectType {
			return true
		}
	}
	return false
}

// Can reports whether the actor may do action on objectType in every department of depts; network asks for an
// action that reaches other hospitals. Empty depts means the target has no department (a list, a workflow).
func (a Actor) Can(action, objectType string, depts []string, network bool) bool {
	need := 1
	for _, d := range depts {
		if d != a.DepartmentID {
			need = 2
		}
	}
	if network {
		need = 3
	}
	for _, g := range a.Grants {
		if g.Action == action && g.ObjectType == objectType && scopeRank[g.Scope] >= need {
			return true
		}
	}
	return false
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
