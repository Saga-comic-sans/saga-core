package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Event payloads (backend/events/v1/*.schema.json). Hospitals are named by
// node id: peer ids are local to each node.

type wireWorkflow struct {
	ID               uuid.UUID  `json:"id"`
	Node             string     `json:"node"` // defining hospital
	Code             string     `json:"code"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	Danger           string     `json:"danger"`
	Resource         string     `json:"resource"`
	ResourceType     string     `json:"resourceType"`
	Targets          []string   `json:"targets"` // empty: every peer
	NearestFirst     bool       `json:"nearestFirst"`
	MaxResponders    int        `json:"maxResponders"`
	Roles            []string   `json:"roles"`
	Fields           []Field    `json:"fields"`
	ResponseMinutes  int        `json:"responseMinutes"`
	Escalate         bool       `json:"escalate"`
	EscalateTo       string     `json:"escalateTo"`
	NotifySms        bool       `json:"notifySms"`
	Banner           bool       `json:"banner"`
	Nodes            []Node     `json:"nodes"`
	Status           string     `json:"status"`
	PublishedVersion int        `json:"publishedVersion"`
	DefinedBy        string     `json:"definedBy"`
	PublishedAt      *time.Time `json:"publishedAt,omitempty"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	Scope            string     `json:"scope,omitempty"`
	Actions          []Action   `json:"actions,omitempty"`
}

type wireRunBody struct {
	ID              uuid.UUID         `json:"id"`
	WorkflowVersion int               `json:"workflowVersion"`
	To              []string          `json:"to"`
	Title           string            `json:"title"`
	Detail          string            `json:"detail"`
	Danger          string            `json:"danger"`
	Values          map[string]string `json:"values"`
	DueAt           time.Time         `json:"dueAt"`
	CreatedAt       time.Time         `json:"createdAt"`
}

type runCreated struct {
	Run      wireRunBody  `json:"run"`
	Workflow wireWorkflow `json:"workflow"`
}

type runResponded struct {
	RunID      uuid.UUID `json:"runId"`
	Decision   string    `json:"decision"`
	Note       string    `json:"note,omitempty"`
	Responder  string    `json:"responder"`
	AnsweredAt time.Time `json:"answeredAt"`
}

type runFulfilled struct {
	RunID uuid.UUID `json:"runId"`
	At    time.Time `json:"at"`
}

func wireRun(r Run, to []string) wireRunBody {
	return wireRunBody{
		ID: r.ID, WorkflowVersion: r.WorkflowVersion, To: to, Title: r.Title, Detail: r.Detail, Danger: r.Danger,
		Values: r.Values, DueAt: r.DueAt, CreatedAt: r.CreatedAt,
	}
}

func (s *Service) wire(ctx context.Context, tx domain.Tx, w Workflow) (wireWorkflow, error) {
	definer, err := s.d.Repo.PeersByIDs(ctx, tx, []uuid.UUID{w.HospitalID})
	if err != nil {
		return wireWorkflow{}, err
	}
	if len(definer) == 0 {
		return wireWorkflow{}, fmt.Errorf("workflow %s: defining hospital %s unknown: %w", w.ID, w.HospitalID, domain.ErrConflict)
	}
	out := wireWorkflow{
		ID: w.ID, Node: definer[0].NodeID, Code: w.Code, Title: w.Title, Description: w.Description, Danger: w.Danger,
		Resource: w.Resource, ResourceType: w.ResourceType, Targets: []string{}, NearestFirst: w.NearestFirst,
		MaxResponders: w.MaxResponders, Roles: w.Roles, Fields: w.Fields, ResponseMinutes: w.ResponseMinutes,
		Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySms, Banner: w.Banner, Nodes: w.Nodes,
		Status: w.Status, PublishedVersion: w.PublishedVersion, DefinedBy: w.DefinedBy, PublishedAt: w.PublishedAt,
		UpdatedAt: w.UpdatedAt, Scope: w.Scope, Actions: w.Actions,
	}
	if w.Targets != nil {
		peers, err := s.targetNodes(ctx, tx, w.Targets)
		if err != nil {
			return wireWorkflow{}, err
		}
		for _, p := range peers {
			out.Targets = append(out.Targets, p.NodeID)
		}
	}
	return out, nil
}

// Apply stores an event another hospital sent, inside the inbox transaction.
// origin is the sender's node id.
func (s *Service) Apply(ctx context.Context, tx domain.Tx, origin, typ string, data []byte) error {
	from, err := s.peer(ctx, tx, origin)
	if err != nil {
		return err
	}
	switch typ {
	case EventPublished:
		var w wireWorkflow
		if err := json.Unmarshal(data, &w); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		if w.Node != origin {
			return fmt.Errorf("%s: %s published a workflow of %s", typ, origin, w.Node)
		}
		return s.storePeerWorkflow(ctx, tx, w)
	case EventRunCreated:
		var e runCreated
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyRunCreated(ctx, tx, from, e)
	case EventRunResponded:
		var e runResponded
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyRunResponded(ctx, tx, from, e)
	case EventRunFulfilled, EventRunCancelled, EventRunReceived:
		var e runFulfilled
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		switch typ {
		case EventRunCancelled:
			return s.applyRunCancelled(ctx, tx, from, e)
		case EventRunReceived:
			return s.applyRunReceived(ctx, tx, from, e)
		}
		return s.applyRunFulfilled(ctx, tx, from, e)
	}
	return fmt.Errorf("workflow: no handler for %q", typ)
}

func (s *Service) peer(ctx context.Context, tx domain.Tx, node string) (Peer, error) {
	peers, err := s.d.Repo.PeersByNodes(ctx, tx, []string{node})
	if err != nil {
		return Peer{}, err
	}
	if len(peers) == 0 {
		return Peer{}, fmt.Errorf("workflow: unknown node %q: %w", node, domain.ErrNotFound)
	}
	return peers[0], nil
}

// storePeerWorkflow keeps a definition of another hospital, read-only. A
// workflow of this node coming back (in a run another hospital forwards) is
// left alone.
func (s *Service) storePeerWorkflow(ctx context.Context, tx domain.Tx, w wireWorkflow) error {
	definer, err := s.peer(ctx, tx, w.Node)
	if err != nil {
		return err
	}
	if definer.IsSelf {
		return nil
	}
	var targets []uuid.UUID
	if len(w.Targets) > 0 {
		peers, err := s.d.Repo.PeersByNodes(ctx, tx, w.Targets)
		if err != nil {
			return err
		}
		targets = make([]uuid.UUID, len(peers))
		for i, p := range peers {
			targets[i] = p.ID
		}
	}
	return s.d.Repo.UpsertPeerWorkflow(ctx, tx, normalise(Workflow{
		ID: w.ID, OriginPeerID: &definer.ID, HospitalID: definer.ID, Code: w.Code, Title: w.Title,
		Description: w.Description, Danger: w.Danger, Resource: w.Resource, ResourceType: w.ResourceType, Targets: targets,
		NearestFirst: w.NearestFirst, MaxResponders: w.MaxResponders, Roles: w.Roles, Fields: w.Fields,
		ResponseMinutes: w.ResponseMinutes, Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySms: w.NotifySms,
		Banner: w.Banner, Nodes: w.Nodes, Status: w.Status, PublishedVersion: w.PublishedVersion, DefinedBy: w.DefinedBy,
		PublishedAt: w.PublishedAt, UpdatedAt: w.UpdatedAt, Scope: w.Scope, Actions: w.Actions,
	}))
}

func (s *Service) applyRunCreated(ctx context.Context, tx domain.Tx, from Peer, e runCreated) error {
	// Only the defining hospital may update its definition. A copy of a third
	// hospital's workflow is stored only when this node has none yet.
	store := e.Workflow.Node == from.NodeID
	if !store {
		_, err := s.d.Repo.Workflow(ctx, tx, e.Workflow.ID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		store = err != nil
	}
	if store {
		if err := s.storePeerWorkflow(ctx, tx, e.Workflow); err != nil {
			return err
		}
	}
	peers, err := s.d.Repo.PeersByNodes(ctx, tx, e.Run.To)
	if err != nil {
		return err
	}
	to := make([]uuid.UUID, len(peers))
	for i, p := range peers {
		to[i] = p.ID
	}
	values := e.Run.Values
	if values == nil {
		values = map[string]string{}
	}
	if err := s.d.Repo.InsertRun(ctx, tx, Run{
		ID: e.Run.ID, WorkflowID: e.Workflow.ID, WorkflowVersion: e.Run.WorkflowVersion, FromPeerID: from.ID, ToPeerIDs: to,
		Title: e.Run.Title, Detail: e.Run.Detail, Danger: e.Run.Danger, Values: values, Status: RunPending,
		DueAt: e.Run.DueAt, CreatedAt: e.Run.CreatedAt,
	}); err != nil {
		return err
	}
	id := e.Run.ID
	if err := s.log(ctx, tx, id, "received", from.Name, "", "Received from "+from.Name); err != nil {
		return err
	}
	if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: EventRunReceived, Aggregate: "run", AggregateID: id, To: []string{from.NodeID},
		Data: runFulfilled{RunID: id, At: s.d.Clock.Now()},
	}); err != nil {
		return err
	}
	body := e.Run.Detail
	if body != "" {
		body += ". "
	}
	body += "Answer by " + e.Run.DueAt.UTC().Format("15:04 UTC") + "."
	if err := s.d.Notifier.Notify(ctx, tx, domain.Notice{
		Kind: domain.NoticeRequest, Title: from.Name + ": " + e.Run.Title, Body: body, Href: "/workflows", RunID: &id,
	}); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: id})
}

func (s *Service) applyRunResponded(ctx context.Context, tx domain.Tx, from Peer, e runResponded) error {
	if e.Decision != RunAccepted && e.Decision != RunDeclined {
		return fmt.Errorf("%s: decision %q", EventRunResponded, e.Decision)
	}
	r, err := s.d.Repo.RunForUpdate(ctx, tx, e.RunID)
	if err != nil {
		return err
	}
	if !r.Outgoing || !slices.Contains(r.ToPeerIDs, from.ID) {
		return fmt.Errorf("%s: %s answered run %s it was not asked", EventRunResponded, from.NodeID, e.RunID)
	}
	if err := s.d.Repo.UpsertResponse(ctx, tx, Response{
		RunID: r.ID, PeerID: from.ID, Decision: e.Decision, Reason: e.Note, Responder: e.Responder + ", " + from.Name,
		AnsweredAt: e.AnsweredAt,
	}); err != nil {
		return err
	}
	w, err := s.d.Repo.Workflow(ctx, tx, r.WorkflowID)
	if err != nil {
		return err
	}
	line := e.Responder + " accepted"
	if e.Decision == RunDeclined {
		line = e.Responder + " declined: " + e.Note
	} else if e.Note != "" {
		line += ": " + e.Note
	}
	if err := s.log(ctx, tx, r.ID, e.Decision, from.Name, e.Responder, line); err != nil {
		return err
	}
	if _, err := s.settle(ctx, tx, r, w, e.Decision, s.d.Clock.Now()); err != nil {
		return err
	}
	title, body := from.Name+" accepted: "+r.Title, "Answered by "+e.Responder+"."
	if e.Decision == RunDeclined {
		title, body = from.Name+" declined: "+r.Title, "Reason: "+e.Note
	}
	id := r.ID
	if err := s.d.Notifier.Notify(ctx, tx, domain.Notice{
		StaffID: r.LaunchedBy, Kind: domain.NoticeRequest, Title: title, Body: body, Href: "/workflows", RunID: &id,
	}); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: id})
}

func (s *Service) applyRunFulfilled(ctx context.Context, tx domain.Tx, from Peer, e runFulfilled) error {
	r, err := s.d.Repo.RunForUpdate(ctx, tx, e.RunID)
	if err != nil {
		return err
	}
	if r.Outgoing || r.FromPeerID != from.ID {
		return fmt.Errorf("%s: %s did not launch run %s", EventRunFulfilled, from.NodeID, e.RunID)
	}
	if r.Status != RunAccepted {
		return nil
	}
	self, err := s.d.Repo.SelfPeer(ctx, tx)
	if err != nil {
		return err
	}
	if err := s.d.Repo.MarkResponseFulfilled(ctx, tx, r.ID, self.ID); err != nil {
		return err
	}
	if err := s.d.Repo.SetRunStatus(ctx, tx, r.ID, RunFulfilled, e.At); err != nil {
		return err
	}
	if err := s.log(ctx, tx, r.ID, "fulfilled", from.Name, "", from.Name+" marked the request fulfilled"); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: r.ID})
}

// askNext sends a nearest-first run to the next waiting hospital after a
// decline. It reports whether one was asked.
func (s *Service) askNext(ctx context.Context, tx domain.Tx, r Run, w Workflow, now time.Time) (bool, error) {
	next, err := s.d.Repo.AskNextPeer(ctx, tx, r.ID, now)
	if err != nil || next == nil {
		return false, err
	}
	peers, err := s.d.Repo.PeersByIDs(ctx, tx, append(slices.Clone(r.ToPeerIDs), *next))
	if err != nil {
		return false, err
	}
	var to []string
	target := ""
	for _, p := range peers {
		if p.IsSelf {
			continue
		}
		to = append(to, p.NodeID)
		if p.ID == *next {
			target = p.NodeID
		}
	}
	if target == "" {
		return false, nil // left the network meanwhile
	}
	name := target
	for _, p := range peers {
		if p.ID == *next {
			name = p.Name
		}
	}
	if err := s.log(ctx, tx, r.ID, "asked_next", name, "", "Asked "+name+", the next nearest"); err != nil {
		return false, err
	}
	wire, err := s.wire(ctx, tx, w)
	if err != nil {
		return false, err
	}
	_, err = s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: EventRunCreated, Aggregate: "run", AggregateID: r.ID, To: []string{target},
		Data: runCreated{Run: wireRun(r, to), Workflow: wire},
	})
	return err == nil, err
}

func (s *Service) applyRunCancelled(ctx context.Context, tx domain.Tx, from Peer, e runFulfilled) error {
	r, err := s.d.Repo.RunForUpdate(ctx, tx, e.RunID)
	if err != nil {
		return err
	}
	if r.Outgoing || r.FromPeerID != from.ID {
		return fmt.Errorf("%s: %s did not launch run %s", EventRunCancelled, from.NodeID, e.RunID)
	}
	switch r.Status {
	case RunPending, RunQueued, RunEscalated, RunExpired:
	default:
		return nil // already answered here
	}
	if err := s.d.Repo.SetRunStatus(ctx, tx, r.ID, RunCancelled, e.At); err != nil {
		return err
	}
	if err := s.log(ctx, tx, r.ID, "cancelled", from.Name, "", from.Name+" no longer needs an answer"); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: r.ID})
}

// applyRunReceived logs that a target stored the run: the requester's proof
// of delivery.
func (s *Service) applyRunReceived(ctx context.Context, tx domain.Tx, from Peer, e runFulfilled) error {
	r, err := s.d.Repo.RunForUpdate(ctx, tx, e.RunID)
	if err != nil {
		return err
	}
	if !r.Outgoing || !slices.Contains(r.ToPeerIDs, from.ID) {
		return fmt.Errorf("%s: run %s was not sent to %s", EventRunReceived, e.RunID, from.NodeID)
	}
	if err := s.log(ctx, tx, r.ID, "delivered", from.Name, "", "Delivered to "+from.Name); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: r.ID})
}
