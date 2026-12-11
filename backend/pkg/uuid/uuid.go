package uuid

import (
	"fmt"

	guuid "github.com/google/uuid"
)

type UUID = guuid.UUID

var Nil = guuid.Nil

func New() UUID { return guuid.Must(guuid.NewV7()) }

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
