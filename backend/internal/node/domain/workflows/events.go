package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Event types this package sends and applies (registered in outbox.DefaultRegistry).
const (
	TypeWorkflowPublished = "workflow.published"
	TypeWorkflowArchived  = "workflow.archived"
	TypeRunCreated        = "run.created"
	TypeRunAnswered       = "run.answered"
	TypeRunFulfilled      = "run.fulfilled"
)

const (
	aggregateWorkflow = "workflow"
	aggregateRun      = "run"
)

// PublishedData is the data of workflow.published
// (backend/events/v1/workflow.published.schema.json). Targets are node ids; null means every hospital.
type PublishedData struct {
	Code             string    `json:"code"`
	Title            string    `json:"title"`
	Description      string    `json:"description"`
	Danger           string    `json:"danger"`
	Resource         string    `json:"resource"`
	ResourceType     string    `json:"resource_type"`
	Targets          []string  `json:"targets"`
	NearestFirst     bool      `json:"nearest_first"`
	MaxResponders    int       `json:"max_responders"`
	Roles            []string  `json:"roles"`
	Fields           []Field   `json:"fields"`
	ResponseMinutes  int       `json:"response_minutes"`
	Escalate         bool      `json:"escalate"`
	EscalateTo       string    `json:"escalate_to"`
	NotifySMS        bool      `json:"notify_sms"`
	Banner           bool      `json:"banner"`
	Nodes            []Node    `json:"nodes"`
	PublishedVersion int       `json:"published_version"`
	DefinedBy        string    `json:"defined_by"`
	PublishedAt      time.Time `json:"published_at"`
}

// ArchivedData is the data of workflow.archived (backend/events/v1/workflow.archived.schema.json).
type ArchivedData struct {
	Code             string `json:"code"`
	PublishedVersion int    `json:"published_version"`
}

// RunCreatedData is the data of run.created (backend/events/v1/run.created.schema.json):
// a request to the targets, with the definition it runs (ADR-007). Targets are node ids.
type RunCreatedData struct {
	RunID         uuid.UUID         `json:"run_id"`
	Title         string            `json:"title"`
	Detail        string            `json:"detail"`
	Danger        string            `json:"danger"`
	Values        map[string]string `json:"values"`
	Targets       []string          `json:"targets"`
	MaxResponders int               `json:"max_responders"`
	DueAt         time.Time         `json:"due_at"`
	CreatedAt     time.Time         `json:"created_at"`
	LaunchedBy    string            `json:"launched_by"`
	Workflow      PublishedData     `json:"workflow"`
}

// RunAnsweredData is the data of run.answered (backend/events/v1/run.answered.schema.json),
// sent by a target to the node that launched the run.
type RunAnsweredData struct {
	RunID      uuid.UUID `json:"run_id"`
	Decision   string    `json:"decision"`
	Reason     string    `json:"reason"`
	Responder  string    `json:"responder"`
	AnsweredAt time.Time `json:"answered_at"`
}

// RunFulfilledData is the data of run.fulfilled (backend/events/v1/run.fulfilled.schema.json),
// sent by the launching node to the hospitals whose accept counted.
type RunFulfilledData struct {
	RunID       uuid.UUID `json:"run_id"`
	FulfilledAt time.Time `json:"fulfilled_at"`
}

// decode reads event data; a payload that does not parse is a validation error,
// as redelivery cannot fix it.
func decode[T any](raw []byte, typ string) (T, error) {
	var d T
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, domain.Invalid("data", typ+": "+err.Error())
	}
	return d, nil
}

func errorsIsNotFound(err error) bool { return errors.Is(err, domain.ErrNotFound) }

// to returns the node ids w is sent to: "all", or its targets that are still peers.
func (p peers) to(w Workflow) []string {
	if w.Targets == nil {
		return []string{"all"}
	}
	out := make([]string, 0, len(w.Targets))
	for _, t := range w.Targets {
		if h, ok := p.byID[t]; ok && !h.IsSelf {
			out = append(out, h.Node)
		}
	}
	return out
}

// publishedData is w as workflow.published (and run.created) carry it.
func publishedData(p peers, w Workflow) PublishedData {
	data := PublishedData{
		Code: w.Code, Title: w.Title, Description: w.Description, Danger: w.Danger, Resource: w.Resource,
		ResourceType: w.ResourceType, NearestFirst: w.NearestFirst, MaxResponders: w.MaxResponders, Roles: w.Roles,
		Fields: w.Fields, ResponseMinutes: w.ResponseMinutes, Escalate: w.Escalate, EscalateTo: w.EscalateTo,
		NotifySMS: w.NotifySMS, Banner: w.Banner, Nodes: w.Nodes, PublishedVersion: w.PublishedVersion,
		DefinedBy: w.DefinedBy, PublishedAt: w.UpdatedAt.UTC(),
	}
	if w.PublishedAt != nil {
		data.PublishedAt = w.PublishedAt.UTC()
	}
	if w.Targets != nil {
		data.Targets = p.to(w)
	}
	return data
}

func (s *Service) emitPublished(ctx context.Context, tx domain.Tx, p peers, w Workflow) error {
	to := p.to(w)
	if len(to) == 0 {
		return nil
	}
	_, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: TypeWorkflowPublished, Aggregate: aggregateWorkflow, AggregateID: w.ID, To: to, Data: publishedData(p, w),
	})
	return err
}

func (s *Service) emitArchived(ctx context.Context, tx domain.Tx, p peers, w Workflow) error {
	to := p.to(w)
	if len(to) == 0 {
		return nil
	}
	_, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: TypeWorkflowArchived, Aggregate: aggregateWorkflow, AggregateID: w.ID, To: to,
		Data: ArchivedData{Code: w.Code, PublishedVersion: w.PublishedVersion},
	})
	return err
}

// ApplyPublished stores a definition another node published, inside tx (the
// inbox transaction). An invalid payload is a validation error: redelivery
// cannot fix it.
func (s *Service) ApplyPublished(ctx context.Context, tx domain.Tx, origin string, raw []byte) error {
	d, err := decode[PublishedData](raw, TypeWorkflowPublished)
	if err != nil {
		return err
	}
	p, err := s.peers(ctx, tx)
	if err != nil {
		return err
	}
	_, err = s.storeReceived(ctx, tx, p, origin, d)
	return err
}

// storeReceived upserts the copy of d sent by origin and returns its row.
func (s *Service) storeReceived(ctx context.Context, tx domain.Tx, p peers, origin string, d PublishedData) (Workflow, error) {
	from, ok := p.byNode[origin]
	if !ok || from.IsSelf {
		return Workflow{}, fmt.Errorf("workflow from %q: unknown peer: %w", origin, domain.ErrNotFound)
	}
	if d.Code == "" || d.PublishedVersion < 1 {
		return Workflow{}, domain.Invalid("data", "workflow.published needs a code and a published version")
	}
	draft := Draft{
		Title: d.Title, Description: d.Description, Danger: d.Danger, Resource: d.Resource, ResourceType: d.ResourceType,
		NearestFirst: d.NearestFirst, MaxResponders: d.MaxResponders, Roles: d.Roles, Fields: d.Fields,
		ResponseMinutes: d.ResponseMinutes, Escalate: d.Escalate, EscalateTo: d.EscalateTo, NotifySMS: d.NotifySMS,
		Banner: d.Banner, Nodes: d.Nodes,
	}
	if f := draft.check(); len(f) > 0 {
		return Workflow{}, &domain.ValidationError{Fields: f}
	}
	now := s.d.Clock.Now()
	published := d.PublishedAt
	w := Workflow{
		ID: s.d.IDs.New(), OriginPeerID: &from.ID, Code: d.Code, Title: draft.Title, Description: draft.Description,
		Danger: draft.Danger, Resource: draft.Resource, ResourceType: draft.ResourceType, NearestFirst: draft.NearestFirst,
		MaxResponders: draft.MaxResponders, Roles: draft.Roles, Fields: draft.Fields, ResponseMinutes: draft.ResponseMinutes,
		Escalate: draft.Escalate, EscalateTo: draft.EscalateTo, NotifySMS: draft.NotifySMS, Banner: draft.Banner,
		Nodes: draft.Nodes, Status: StatusActive, PublishedVersion: d.PublishedVersion, DefinedBy: d.DefinedBy,
		PublishedAt: &published, UpdatedAt: now,
	}
	if d.Targets != nil {
		w.Targets = []uuid.UUID{}
		for _, n := range d.Targets {
			if h, ok := p.byNode[n]; ok {
				w.Targets = append(w.Targets, h.ID)
			}
		}
	}
	changed, err := s.d.Repo.UpsertReceivedWorkflow(ctx, tx, w, now)
	if err != nil {
		return Workflow{}, err
	}
	id, err := s.d.Repo.ReceivedWorkflowID(ctx, tx, from.ID, d.Code)
	if err != nil {
		return Workflow{}, err
	}
	stored, err := s.d.Repo.Workflow(ctx, tx, id)
	if err != nil || !changed {
		return stored, err
	}
	return stored, s.received(ctx, tx, now, "received", stored, from.Name)
}

// ApplyArchived archives the copy of a definition its node archived.
func (s *Service) ApplyArchived(ctx context.Context, tx domain.Tx, origin string, raw []byte) error {
	d, err := decode[ArchivedData](raw, TypeWorkflowArchived)
	if err != nil {
		return err
	}
	if d.Code == "" {
		return domain.Invalid("data", "workflow.archived needs a code")
	}
	p, err := s.peers(ctx, tx)
	if err != nil {
		return err
	}
	from, ok := p.byNode[origin]
	if !ok || from.IsSelf {
		return fmt.Errorf("workflow from %q: unknown peer: %w", origin, domain.ErrNotFound)
	}
	now := s.d.Clock.Now()
	changed, err := s.d.Repo.ArchiveReceivedWorkflow(ctx, tx, from.ID, d.Code, d.PublishedVersion, now)
	if err != nil || !changed {
		return err
	}
	id, err := s.d.Repo.ReceivedWorkflowID(ctx, tx, from.ID, d.Code)
	if err != nil {
		return err
	}
	w, err := s.d.Repo.Workflow(ctx, tx, id)
	if err != nil {
		return err
	}
	return s.received(ctx, tx, now, "archived", w, from.Name)
}

// received audits a change another hospital made to its own definition.
func (s *Service) received(ctx context.Context, tx domain.Tx, now time.Time, action string, w Workflow, from string) error {
	e := domain.AuditEntry{
		ActorName: "System", Action: action, Target: w.Label() + " from " + from,
		ObjectType: "workflow", ObjectID: &w.ID, At: now,
	}
	if err := s.d.Audit.Record(ctx, tx, e); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventWorkflow, ID: w.ID})
}
