package ids

import "github.com/hikiuzrx/saga/pkg/uuid"

type UUIDv7 struct{}

func (UUIDv7) New() uuid.UUID { return uuid.New() }
