// Package uuid is saga's single source of identifiers. Every id is a UUIDv7
// (time-ordered, RFC 9562). sqlc maps Postgres uuid columns to this type and
// the schema rejects non-v7 values with a CHECK constraint.
package uuid

import (
	"fmt"

	guuid "github.com/google/uuid"
)

// UUID is an alias so sqlc-generated code (which uses google/uuid) and saga
// code share one type without conversions.
type UUID = guuid.UUID

// Nil is the zero UUID.
var Nil = guuid.Nil

// New returns a fresh UUIDv7. It panics only if the system random source fails.
func New() UUID { return guuid.Must(guuid.NewV7()) }

// Parse parses s and requires it to be a version 7 UUID.
func Parse(s string) (UUID, error) {
	u, err := guuid.Parse(s)
	if err != nil {
		return Nil, err
	}
	if u.Version() != 7 {
		return Nil, fmt.Errorf("uuid: %s is version %d, want 7", s, u.Version())
	}
	return u, nil
}
