// Package ids generates time-ordered identifiers (see pkg/uuid).
package ids

import "github.com/hikiuzrx/saga/pkg/uuid"

// UUIDv7 makes real ids; it satisfies the domain's IDs interface.
type UUIDv7 struct{}

// New returns a fresh UUIDv7.
func (UUIDv7) New() uuid.UUID { return uuid.New() }
