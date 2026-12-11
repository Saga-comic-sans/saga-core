package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/outbox"
	"github.com/hikiuzrx/saga/pkg/json"
)

// Events implements domain.Emitter with an outbox.Emitter.
type Events struct{ emitter *outbox.Emitter }

var _ domain.Emitter = Events{}

func NewEvents(e *outbox.Emitter) Events { return Events{emitter: e} }

func (ev Events) Emit(ctx context.Context, tx domain.Tx, p domain.PeerEvent) (domain.EmittedEvent, error) {
	t, ok := tx.(pgx.Tx)
	if !ok {
		return domain.EmittedEvent{}, errors.New("outbox: Emit needs the caller's transaction")
	}
	var data json.RawMessage
	if p.Data != nil {
		b, err := json.Marshal(p.Data)
		if err != nil {
			return domain.EmittedEvent{}, fmt.Errorf("outbox data: %w", err)
		}
		data = b
	}
	e, err := ev.emitter.Emit(ctx, t, outbox.Event{
		To: outbox.Targets(p.To), Type: p.Type, Aggregate: p.Aggregate, AggregateID: p.AggregateID, Data: data,
	})
	switch {
	case errors.Is(err, outbox.ErrBadTargets):
		return domain.EmittedEvent{}, domain.Invalid("to", err.Error())
	case errors.Is(err, outbox.ErrUnknownType):
		return domain.EmittedEvent{}, domain.Invalid("type", err.Error())
	case errors.Is(err, outbox.ErrInvalidEvent):
		return domain.EmittedEvent{}, domain.Invalid("event", err.Error())
	case err != nil:
		return domain.EmittedEvent{}, mapErr(err)
	}
	return domain.EmittedEvent{ID: e.ID, Subjects: outbox.Subjects(e)}, nil
}
