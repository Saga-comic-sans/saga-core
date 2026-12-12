package workflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const (
	StatusActive   = "active"
	StatusDraft    = "draft"
	StatusArchived = "archived"
)

// Event types this package sends to and receives from other hospitals.
const (
	EventPublished    = "workflow.published"
	EventRunCreated   = "run.created"
	EventRunResponded = "run.responded"
	EventRunFulfilled = "run.fulfilled"
	EventRunCancelled = "run.cancelled"
	EventRunReceived  = "run.received"
)

// Scopes: who is asked when the workflow runs.
const (
	ScopeExternal = "external" // other hospitals
	ScopeInternal = "internal" // this hospital's executors
	ScopeBoth     = "both"
)

// EventTypes lists the inbound types Apply handles.
var EventTypes = []string{EventPublished, EventRunCreated, EventRunResponded, EventRunFulfilled, EventRunCancelled, EventRunReceived}

type Field struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

type Node struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// Workflow is a request definition. OriginPeerID is nil for one defined here;
// a peer's published definition is stored read-only with its sender.
type Workflow struct {
	ID               uuid.UUID
	OriginPeerID     *uuid.UUID
	HospitalID       uuid.UUID
	Code             string
	Title            string
	Description      string
	Danger           string
	Resource         string
	ResourceType     string
	Targets          []uuid.UUID // nil: every peer
	NearestFirst     bool
	MaxResponders    int
	Roles            []string
	Fields           []Field
	ResponseMinutes  int
	Escalate         bool
	EscalateTo       string
	NotifySms        bool
	Banner           bool
	Nodes            []Node
	Status           string
	PublishedVersion int
	DefinedBy        string
	PublishedAt      *time.Time
	UpdatedAt        time.Time
	Runs             int
	Version          int64
	Scope            string
	Actions          []Action
}

func (w Workflow) Own() bool { return w.OriginPeerID == nil }

func (w Workflow) asksPeers() bool { return w.Scope != ScopeInternal }

func (w Workflow) asksSelf() bool { return w.Scope == ScopeInternal || w.Scope == ScopeBoth }

// Peer is a hospital as this node knows it.
type Peer struct {
	ID       uuid.UUID
	NodeID   string
	Name     string
	IsSelf   bool
	Lat, Lng *float64
}

type Repo interface {
	ListWorkflows(ctx context.Context, tx domain.Tx) ([]Workflow, error)
	Workflow(ctx context.Context, tx domain.Tx, id uuid.UUID) (Workflow, error)
	WorkflowForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Workflow, error)
	NextWorkflowNumber(ctx context.Context, tx domain.Tx) (int, error)
	InsertWorkflow(ctx context.Context, tx domain.Tx, w Workflow) error
	// SaveWorkflow writes an own workflow at w.Version and returns the new version.
	SaveWorkflow(ctx context.Context, tx domain.Tx, w Workflow) (int64, error)
	UpsertPeerWorkflow(ctx context.Context, tx domain.Tx, w Workflow) error

	SelfPeer(ctx context.Context, tx domain.Tx) (Peer, error)
	ActivePeers(ctx context.Context, tx domain.Tx) ([]Peer, error)
	PeersByIDs(ctx context.Context, tx domain.Tx, ids []uuid.UUID) ([]Peer, error)
	PeersByNodes(ctx context.Context, tx domain.Tx, nodes []string) ([]Peer, error)

	InsertRun(ctx context.Context, tx domain.Tx, r Run) error
	ListRuns(ctx context.Context, tx domain.Tx) ([]Run, error)
	RunForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Run, error)
	SetRunStatus(ctx context.Context, tx domain.Tx, id uuid.UUID, status string, at time.Time) error
	UpsertResponse(ctx context.Context, tx domain.Tx, r Response) error
	MarkResponseFulfilled(ctx context.Context, tx domain.Tx, runID, peerID uuid.UUID) error
	ResponseCounts(ctx context.Context, tx domain.Tx, runID uuid.UUID) (accepted, declined int, err error)
	AcceptedPeers(ctx context.Context, tx domain.Tx, runID uuid.UUID) ([]string, error)
	CloseOverdueRuns(ctx context.Context, tx domain.Tx, now time.Time) ([]Closed, error)
	// AskNextPeer moves the first waiting hospital of a run to the asked ones;
	// nil when none waits.
	AskNextPeer(ctx context.Context, tx domain.Tx, runID uuid.UUID, at time.Time) (*uuid.UUID, error)
	ClearWaitingPeers(ctx context.Context, tx domain.Tx, runID uuid.UUID) error
	UnansweredPeers(ctx context.Context, tx domain.Tx, runID uuid.UUID) ([]string, error)
	// Executor returns a staff member's role name and whether they administer the network.
	// Executor is a staff member's role, admin flag and whether their department is closed.
	Executor(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (role string, admin, deptClosed bool, err error)
	Answered(ctx context.Context, tx domain.Tx, runID, peerID uuid.UUID) (bool, error)

	InsertRunEvent(ctx context.Context, tx domain.Tx, e LogEntry) error
	ListRunEvents(ctx context.Context, tx domain.Tx, runID uuid.UUID) ([]LogEntry, error)
}

type Deps struct {
	// Steps runs action steps; nil refuses every step.
	Steps    Steps
	Tx       domain.TxRunner
	Repo     Repo
	Audit    domain.Auditor
	Events   domain.Emitter
	Publish  domain.Publisher
	Notifier domain.Notifier
	Clock    domain.Clock
	IDs      domain.IDs
}

type Service struct{ d Deps }

func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) List(ctx context.Context) ([]Workflow, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	return s.d.Repo.ListWorkflows(ctx, nil)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Workflow, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return Workflow{}, err
	}
	return s.d.Repo.Workflow(ctx, nil, id)
}

// DefaultNodes is the canvas of a new draft.
func DefaultNodes() []Node {
	return []Node{
		{ID: "trigger", Kind: "trigger", X: 0, Y: 0},
		{ID: "executors", Kind: "executors", X: 0, Y: 220},
		{ID: "data", Kind: "data", X: 300, Y: 70},
		{ID: "resource", Kind: "resource", X: 600, Y: 0},
		{ID: "targets", Kind: "targets", X: 600, Y: 230},
		{ID: "danger", Kind: "danger", X: 900, Y: 110},
		{ID: "response", Kind: "response", X: 900, Y: 380},
	}
}

func (s *Service) CreateDraft(ctx context.Context) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		n, err := s.d.Repo.NextWorkflowNumber(ctx, tx)
		if err != nil {
			return err
		}
		self, err := s.d.Repo.SelfPeer(ctx, tx)
		if err != nil {
			return err
		}
		out = Workflow{
			ID: s.d.IDs.New(), HospitalID: self.ID, Code: fmt.Sprintf("WF-%03d", n), Title: "Untitled workflow",
			Description: "Describe when hospitals should use this request.", Danger: "medium", Resource: "Beds",
			ResourceType: "bed", NearestFirst: true, MaxResponders: 3, Roles: []string{"Attending physician"},
			Fields:          []Field{{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true}},
			ResponseMinutes: 240, EscalateTo: "Network coordinator", Nodes: DefaultNodes(), Status: StatusDraft,
			DefinedBy: a.Name, UpdatedAt: now, Version: 1, Scope: ScopeExternal, Actions: []Action{},
		}
		if err := s.d.Repo.InsertWorkflow(ctx, tx, out); err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, "drafted", out)
	})
	return out, err
}

// Save replaces the editable parts of an own workflow. Status and published
// version change only through Publish and SetStatus.
func (s *Service) Save(ctx context.Context, id uuid.UUID, ifMatch *int, in Workflow) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	in = normalise(in)
	if err := validate(in); err != nil {
		return Workflow{}, err
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		w, err := s.own(ctx, tx, id)
		if err != nil {
			return err
		}
		if ifMatch != nil && int64(*ifMatch) != w.Version {
			return fmt.Errorf("workflow %s is at version %d: %w", id, w.Version, domain.ErrConflict)
		}
		if err := s.checkTargets(ctx, tx, in.Targets); err != nil {
			return err
		}
		if hasRowStep(in) && !a.Admin {
			// A row step writes past the domain services: only a network administrator defines one.
			return fmt.Errorf("only an administrator may add table row steps: %w", domain.ErrForbidden)
		}
		w.Title, w.Description, w.Danger, w.Resource, w.ResourceType = in.Title, in.Description, in.Danger, in.Resource, in.ResourceType
		w.Targets, w.NearestFirst, w.MaxResponders, w.Roles, w.Fields = in.Targets, in.NearestFirst, in.MaxResponders, in.Roles, in.Fields
		w.ResponseMinutes, w.Escalate, w.EscalateTo, w.NotifySms, w.Banner = in.ResponseMinutes, in.Escalate, in.EscalateTo, in.NotifySms, in.Banner
		w.Nodes, w.DefinedBy, w.Scope, w.Actions = in.Nodes, a.Name, in.Scope, in.Actions
		if out, err = s.save(ctx, tx, w, now); err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, "saved", out)
	})
	return out, err
}

// Publish makes an own workflow active with the next published version and
// sends it to its targets (every peer when it has none).
func (s *Service) Publish(ctx context.Context, id uuid.UUID) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		w, err := s.own(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := validate(w); err != nil {
			return err
		}
		w.Status, w.PublishedVersion, w.PublishedAt, w.DefinedBy = StatusActive, w.PublishedVersion+1, &now, a.Name
		if out, err = s.save(ctx, tx, w, now); err != nil {
			return err
		}
		if err := s.announce(ctx, tx, out); err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, fmt.Sprintf("published v%d of", out.PublishedVersion), out)
	})
	return out, err
}

// SetStatus archives or restores an own workflow; peers that have it learn
// the change.
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, status string) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	if status != StatusActive && status != StatusArchived {
		return Workflow{}, domain.Invalid("status", "Use active or archived")
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		w, err := s.own(ctx, tx, id)
		if err != nil {
			return err
		}
		if status == StatusActive && w.PublishedVersion == 0 {
			return domain.Invalid("status", "Publish this draft to make it active")
		}
		if w.Status == status {
			out = w
			return nil
		}
		w.Status = status
		if out, err = s.save(ctx, tx, w, now); err != nil {
			return err
		}
		if w.PublishedVersion > 0 {
			if err := s.announce(ctx, tx, out); err != nil {
				return err
			}
		}
		action := "restored"
		if status == StatusArchived {
			action = "archived"
		}
		return s.wrote(ctx, tx, a, now, action, out)
	})
	return out, err
}

func (s *Service) own(ctx context.Context, tx domain.Tx, id uuid.UUID) (Workflow, error) {
	w, err := s.d.Repo.WorkflowForUpdate(ctx, tx, id)
	if err != nil {
		return Workflow{}, err
	}
	if !w.Own() {
		return Workflow{}, fmt.Errorf("workflow %s belongs to another hospital: %w", id, domain.ErrForbidden)
	}
	return w, nil
}

func (s *Service) save(ctx context.Context, tx domain.Tx, w Workflow, now time.Time) (Workflow, error) {
	w.UpdatedAt = now
	v, err := s.d.Repo.SaveWorkflow(ctx, tx, w)
	if err != nil {
		return Workflow{}, err
	}
	w.Version = v
	return w, nil
}

// checkTargets refuses targets that are not known peers other than this node.
func (s *Service) checkTargets(ctx context.Context, tx domain.Tx, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	peers, err := s.d.Repo.PeersByIDs(ctx, tx, ids)
	if err != nil {
		return err
	}
	ok := map[uuid.UUID]bool{}
	for _, p := range peers {
		ok[p.ID] = !p.IsSelf
	}
	for _, id := range ids {
		if !ok[id] {
			return domain.Invalid("targets", "Choose hospitals of the network other than this one")
		}
	}
	return nil
}

// targetNodes maps peer ids to node ids; nil ids means every peer.
func (s *Service) targetNodes(ctx context.Context, tx domain.Tx, ids []uuid.UUID) ([]Peer, error) {
	if ids == nil {
		return s.d.Repo.ActivePeers(ctx, tx)
	}
	peers, err := s.d.Repo.PeersByIDs(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := peers[:0]
	for _, p := range peers {
		if !p.IsSelf {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Service) announce(ctx context.Context, tx domain.Tx, w Workflow) error {
	if !w.asksPeers() {
		return nil // an internal workflow stays in this hospital
	}
	wire, err := s.wire(ctx, tx, w)
	if err != nil {
		return err
	}
	to := []string{"all"}
	if w.Targets != nil {
		if to = wire.Targets; len(to) == 0 {
			return nil
		}
	}
	_, err = s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: EventPublished, Aggregate: "workflow", AggregateID: w.ID, To: to, Data: wire,
	})
	return err
}

func (s *Service) wrote(ctx context.Context, tx domain.Tx, a domain.Actor, now time.Time, action string, w Workflow) error {
	e := a.Entry(now, action, w.Code+" "+w.Title)
	e.ObjectType, e.ObjectID = "workflow", &w.ID
	return s.d.Audit.Record(ctx, tx, e)
}

func normalise(w Workflow) Workflow {
	w.Title, w.Description, w.Resource = strings.TrimSpace(w.Title), strings.TrimSpace(w.Description), strings.TrimSpace(w.Resource)
	w.EscalateTo = strings.TrimSpace(w.EscalateTo)
	if w.EscalateTo == "" {
		w.EscalateTo = "Network coordinator"
	}
	if len(w.Targets) == 0 {
		w.Targets = nil
	}
	roles := make([]string, 0, len(w.Roles))
	for _, r := range w.Roles {
		if r = strings.TrimSpace(r); r != "" {
			roles = append(roles, r)
		}
	}
	w.Roles = roles
	for i := range w.Fields {
		w.Fields[i].ID, w.Fields[i].Label = strings.TrimSpace(w.Fields[i].ID), strings.TrimSpace(w.Fields[i].Label)
	}
	if w.Fields == nil {
		w.Fields = []Field{}
	}
	if w.Nodes == nil {
		w.Nodes = []Node{}
	}
	if w.Scope == "" {
		w.Scope = ScopeExternal
	}
	if w.Actions == nil {
		w.Actions = []Action{}
	}
	for i := range w.Actions {
		a := &w.Actions[i]
		a.ID, a.Resource, a.Patient, a.Field = strings.TrimSpace(a.ID), strings.TrimSpace(a.Resource), strings.TrimSpace(a.Patient), strings.TrimSpace(a.Field)
		a.Table, a.Row, a.Role = strings.TrimSpace(a.Table), strings.TrimSpace(a.Row), strings.TrimSpace(a.Role)
	}
	return w
}
