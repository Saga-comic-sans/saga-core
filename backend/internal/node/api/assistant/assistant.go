// Package assistant serves the assistant operations: threads and questions.
package assistant

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/assistant"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Assistant implements the assistant part of gen.StrictServerInterface.
type Assistant struct {
	svc *assistant.Service
}

// New returns the assistant handler.
func New(svc *assistant.Service) *Assistant { return &Assistant{svc: svc} }

// ListThreads implements gen.StrictServerInterface.
func (h *Assistant) ListThreads(ctx context.Context, _ gen.ListThreadsRequestObject) (gen.ListThreadsResponseObject, error) {
	list, err := h.svc.ListThreads(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListThreads200JSONResponse, len(list))
	for i, t := range list {
		out[i] = toThread(t)
	}
	return out, nil
}

// GetThread implements gen.StrictServerInterface.
func (h *Assistant) GetThread(ctx context.Context, req gen.GetThreadRequestObject) (gen.GetThreadResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	t, err := h.svc.GetThread(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.GetThread200JSONResponse(toThread(t)), nil
}

// RenameThread implements gen.StrictServerInterface.
func (h *Assistant) RenameThread(ctx context.Context, req gen.RenameThreadRequestObject) (gen.RenameThreadResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	t, err := h.svc.RenameThread(ctx, id, req.Body.Title)
	if err != nil {
		return nil, err
	}
	return gen.RenameThread200JSONResponse(toThread(t)), nil
}

// DeleteThread implements gen.StrictServerInterface.
func (h *Assistant) DeleteThread(ctx context.Context, req gen.DeleteThreadRequestObject) (gen.DeleteThreadResponseObject, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	if err := h.svc.DeleteThread(ctx, id); err != nil {
		return nil, err
	}
	return gen.DeleteThread204Response{}, nil
}

// AskAssistant implements gen.StrictServerInterface.
func (h *Assistant) AskAssistant(ctx context.Context, req gen.AskAssistantRequestObject) (gen.AskAssistantResponseObject, error) {
	b := req.Body
	in := assistant.AskInput{Question: b.Question, Dept: b.Dept}
	if b.ThreadId != nil {
		id, err := uuid.Parse(*b.ThreadId)
		if err != nil {
			return nil, domain.ErrNotFound
		}
		in.ThreadID = &id
	}
	if b.PatientId != nil {
		id, err := uuid.Parse(*b.PatientId)
		if err != nil {
			return nil, domain.Invalid("patientId", "Not a patient id")
		}
		in.PatientID = &id
	}
	t, err := h.svc.Ask(ctx, in)
	if err != nil {
		return nil, err
	}
	return gen.AskAssistant200JSONResponse(toThread(t)), nil
}

func toThread(t assistant.Thread) gen.AssistantThread {
	out := gen.AssistantThread{
		Id: t.ID.String(), Title: t.Title, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
		Messages: make([]gen.AssistantMessage, len(t.Messages)),
	}
	if t.PatientID != nil {
		id := t.PatientID.String()
		out.PatientId = &id
	}
	for i, m := range t.Messages {
		out.Messages[i] = toMessage(m)
	}
	return out
}

func toMessage(m assistant.Message) gen.AssistantMessage {
	out := gen.AssistantMessage{Id: m.ID.String(), Role: gen.AssistantMessageRole(m.Role), Text: m.Text, At: m.At}
	if len(m.Sources) > 0 {
		src := make([]gen.AssistantSource, len(m.Sources))
		for i, s := range m.Sources {
			src[i] = gen.AssistantSource{Kind: gen.AssistantSourceKind(s.Kind), Id: s.ID, Label: s.Label, Sub: s.Sub}
		}
		out.Sources = &src
	}
	if len(m.Components) > 0 {
		comps := make([]gen.AssistantComponent, len(m.Components))
		for i, c := range m.Components {
			comps[i] = gen.AssistantComponent{Id: c.ID, Type: c.Type, Title: c.Title, Html: c.HTML}
		}
		out.Components = &comps
	}
	return out
}
