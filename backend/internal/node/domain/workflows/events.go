package workflows

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Event types this package sends and applies (registered in outbox.DefaultRegistry).
const (
	TypeWorkflowPublished = "workflow.published"
	TypeWorkflowArchived  = "workflow.archived"
)

const aggregateWorkflow = "workflow"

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

func (s *Service) emitPublished(ctx context.Context, tx domain.Tx, p peers, w Workflow) error {
	to := p.to(w)
	if len(to) == 0 {
		return nil
	}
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
		data.Targets = to
	}
	_, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: TypeWorkflowPublished, Aggregate: aggregateWorkflow, AggregateID: w.ID, To: to, Data: data,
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
	var d PublishedData
	if err := json.Unmarshal(raw, &d); err != nil {
		return domain.Invalid("data", "workflow.published: "+err.Error())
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
	var d ArchivedData
	if err := json.Unmarshal(raw, &d); err != nil {
		return domain.Invalid("data", "workflow.archived: "+err.Error())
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
