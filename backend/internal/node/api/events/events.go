package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const Heartbeat = 25 * time.Second

type Events struct {
	stream    domain.EventStream
	heartbeat time.Duration
}

func New(stream domain.EventStream, heartbeat time.Duration) *Events {
	if heartbeat <= 0 {
		heartbeat = Heartbeat
	}
	return &Events{stream: stream, heartbeat: heartbeat}
}

func (h *Events) StreamEvents(ctx context.Context, _ gen.StreamEventsRequestObject) (gen.StreamEventsResponseObject, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	return stream{ctx: ctx, events: h.stream, staffID: a.StaffID, heartbeat: h.heartbeat}, nil
}

type stream struct {
	ctx       context.Context
	events    domain.EventStream
	staffID   uuid.UUID
	heartbeat time.Duration
}

type data struct {
	ID uuid.UUID `json:"id"`
}

func (s stream) VisitStreamEventsResponse(w http.ResponseWriter) error {
	ch, cancel := s.events.Subscribe(s.staffID)
	defer cancel()

	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return nil
	}
	if err := rc.Flush(); err != nil {
		return nil
	}

	tick := time.NewTicker(s.heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return nil
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return nil
			}
		case e, ok := <-ch:
			if !ok {
				return nil
			}
			b, err := json.Marshal(data{ID: e.ID})
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Name, b); err != nil {
				return nil
			}
		}
		if err := rc.Flush(); err != nil {
			return nil
		}
	}
}
