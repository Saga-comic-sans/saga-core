// Package workflows holds workflow definitions (built in the builder, published
// to other hospitals) and their runs: the network requests between hospitals.
//
// A definition belongs to the node that defined it. Publishing sends it to its
// targets (workflow.published); each target stores the copy as its own row with
// origin_peer_id = the sender, read-only (ADR-007).
package workflows

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Definition statuses.
const (
	StatusDraft    = "draft"
	StatusActive   = "active"
	StatusArchived = "archived"
)

var (
	dangers       = []string{"low", "medium", "high", "critical"}
	resourceTypes = []string{"bed", "equipment", "blood", "pharmacy", "records", "staff"}
	fieldTypes    = []string{"text", "number", "select", "date"}
	nodeKinds     = []string{"trigger", "executors", "data", "resource", "targets", "danger", "approval", "notify", "response"}
	responders    = []int{1, 2, 3, 5}
)

// Limits on what a definition may hold.
const (
	MaxTitle    = 200
	MaxFields   = 30
	MaxRoles    = 20
	MaxNodes    = 50
	MaxResponse = 7 * 24 * 60
)

// Field is one input of the launch form. JSON tags are the stored and sent shape.
type Field struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}

// Node is one block on the builder canvas.
type Node struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// Workflow is a definition. Targets nil means every hospital.
type Workflow struct {
	ID               uuid.UUID
	OriginPeerID     *uuid.UUID
	Code             string
	Title            string
	Description      string
	Danger           string
	Resource         string
	ResourceType     string
	Targets          []uuid.UUID
	NearestFirst     bool
	MaxResponders    int
	Roles            []string
	Fields           []Field
	ResponseMinutes  int
	Escalate         bool
	EscalateTo       string
	NotifySMS        bool
	Banner           bool
	Nodes            []Node
	Status           string
	PublishedVersion int
	DefinedBy        string
	PublishedAt      *time.Time
	UpdatedAt        time.Time
	Version          int
	Runs             int
	// Hospital is the peer id of the defining hospital (this node for local definitions).
	Hospital uuid.UUID
}

// Local reports whether this node defined w (and may change it).
func (w Workflow) Local() bool { return w.OriginPeerID == nil }

// Label is the code and title, as audit and notifications show it.
func (w Workflow) Label() string { return w.Code + " " + w.Title }

// Repo is the storage the service needs; store implements it.
type Repo interface {
	ListPeers(ctx context.Context, tx domain.Tx) ([]platform.Hospital, error)
	ListWorkflows(ctx context.Context, tx domain.Tx) ([]Workflow, error)
	Workflow(ctx context.Context, tx domain.Tx, id uuid.UUID) (Workflow, error)
	WorkflowForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Workflow, error)
	NextWorkflowNumber(ctx context.Context, tx domain.Tx) (int, error)
	InsertWorkflow(ctx context.Context, tx domain.Tx, w Workflow, at time.Time) error
	// SaveWorkflow writes every mutable column of a local definition when its
	// version is still w.Version, and returns the new version (ErrConflict otherwise).
	SaveWorkflow(ctx context.Context, tx domain.Tx, w Workflow, at time.Time) (int, error)
	// UpsertReceivedWorkflow stores a definition another node published, keyed by
	// (origin, code); it reports false when the stored copy is newer.
	UpsertReceivedWorkflow(ctx context.Context, tx domain.Tx, w Workflow, at time.Time) (bool, error)
	ArchiveReceivedWorkflow(ctx context.Context, tx domain.Tx, origin uuid.UUID, code string, publishedVersion int, at time.Time) (bool, error)
	ReceivedWorkflowID(ctx context.Context, tx domain.Tx, origin uuid.UUID, code string) (uuid.UUID, error)

	// ListRuns returns the newest runs with their responses.
	ListRuns(ctx context.Context, tx domain.Tx, limit int) ([]Run, error)
	// RunForUpdate locks a run and returns it with its responses.
	RunForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Run, error)
	// InsertRun stores a run; it reports false when one with its id exists.
	InsertRun(ctx context.Context, tx domain.Tx, r Run) (bool, error)
	// InsertRunResponse stores a hospital's answer; it reports false when that
	// hospital already answered.
	InsertRunResponse(ctx context.Context, tx domain.Tx, runID uuid.UUID, a Response) (bool, error)
	// SaveRunStatus writes r.Status when r.Version is still current and returns
	// the new version (ErrConflict otherwise).
	SaveRunStatus(ctx context.Context, tx domain.Tx, r Run, at time.Time) (int, error)
}

// Deps are the service's collaborators.
type Deps struct {
	Tx       domain.TxRunner
	Repo     Repo
	Audit    domain.Auditor
	Events   domain.Emitter
	Publish  domain.Publisher
	Notifier domain.Notifier
	Clock    domain.Clock
	IDs      domain.IDs
}

// Service runs the workflow rules.
type Service struct{ d Deps }

// NewService returns a Service.
func NewService(d Deps) *Service { return &Service{d: d} }

// peers indexes this node's peers by id and node id.
type peers struct {
	self   platform.Hospital
	byID   map[uuid.UUID]platform.Hospital
	byNode map[string]platform.Hospital
}

func (s *Service) peers(ctx context.Context, tx domain.Tx) (peers, error) {
	list, err := s.d.Repo.ListPeers(ctx, tx)
	if err != nil {
		return peers{}, err
	}
	p := peers{byID: map[uuid.UUID]platform.Hospital{}, byNode: map[string]platform.Hospital{}}
	for _, h := range list {
		p.byID[h.ID], p.byNode[h.Node] = h, h
		if h.IsSelf {
			p.self = h
		}
	}
	if p.self.ID == uuid.Nil {
		return peers{}, fmt.Errorf("workflows: this node has no peers row: %w", domain.ErrNotFound)
	}
	return p, nil
}

func (p peers) hospital(w *Workflow) {
	w.Hospital = p.self.ID
	if w.OriginPeerID != nil {
		w.Hospital = *w.OriginPeerID
	}
}

// List returns local and received definitions.
func (s *Service) List(ctx context.Context) ([]Workflow, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	p, err := s.peers(ctx, nil)
	if err != nil {
		return nil, err
	}
	list, err := s.d.Repo.ListWorkflows(ctx, nil)
	if err != nil {
		return nil, err
	}
	for i := range list {
		p.hospital(&list[i])
	}
	return list, nil
}

// Get returns one definition.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Workflow, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return Workflow{}, err
	}
	p, err := s.peers(ctx, nil)
	if err != nil {
		return Workflow{}, err
	}
	w, err := s.d.Repo.Workflow(ctx, nil, id)
	if err != nil {
		return Workflow{}, err
	}
	p.hospital(&w)
	return w, nil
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

// CreateDraft adds a draft with the next WF-### code.
func (s *Service) CreateDraft(ctx context.Context) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		n, err := s.d.Repo.NextWorkflowNumber(ctx, tx)
		if err != nil {
			return err
		}
		out = Workflow{
			ID: s.d.IDs.New(), Code: fmt.Sprintf("WF-%03d", n), Title: "Untitled workflow",
			Description: "Describe when hospitals should use this request.", Danger: "medium", Resource: "Beds",
			ResourceType: "bed", NearestFirst: true, MaxResponders: 3, Roles: []string{"Attending physician"},
			Fields:          []Field{{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true}},
			ResponseMinutes: 240, EscalateTo: "Network coordinator", Nodes: DefaultNodes(), Status: StatusDraft,
			DefinedBy: a.Name, UpdatedAt: now, Version: 1,
		}
		if err := s.d.Repo.InsertWorkflow(ctx, tx, out, now); err != nil {
			return err
		}
		p.hospital(&out)
		return s.wrote(ctx, tx, a, now, "created", out)
	})
	return out, err
}

// Draft is what the builder may change.
type Draft struct {
	Title, Description, Danger, Resource, ResourceType string
	Targets                                            []uuid.UUID
	NearestFirst                                       bool
	MaxResponders                                      int
	Roles                                              []string
	Fields                                             []Field
	ResponseMinutes                                    int
	Escalate                                           bool
	EscalateTo                                         string
	NotifySMS, Banner                                  bool
	Nodes                                              []Node
}

// Save changes a local definition; its status and published version stay.
// version, when set, must be the current one (If-Match).
func (s *Service) Save(ctx context.Context, id uuid.UUID, version *int, d Draft) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		w, err := s.local(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if err := d.normalise(p); err != nil {
			return err
		}
		w.Title, w.Description, w.Danger, w.Resource, w.ResourceType = d.Title, d.Description, d.Danger, d.Resource, d.ResourceType
		w.Targets, w.NearestFirst, w.MaxResponders, w.Roles, w.Fields = d.Targets, d.NearestFirst, d.MaxResponders, d.Roles, d.Fields
		w.ResponseMinutes, w.Escalate, w.EscalateTo, w.NotifySMS, w.Banner, w.Nodes =
			d.ResponseMinutes, d.Escalate, d.EscalateTo, d.NotifySMS, d.Banner, d.Nodes
		if out, err = s.save(ctx, tx, p, w, now); err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, "edited", out)
	})
	return out, err
}

// Publish makes a local definition active with the next published version and
// sends it to its targets.
func (s *Service) Publish(ctx context.Context, id uuid.UUID) (Workflow, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Workflow{}, err
	}
	now := s.d.Clock.Now()
	var out Workflow
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		w, err := s.local(ctx, tx, id, nil)
		if err != nil {
			return err
		}
		d := w.draft()
		if err := d.normalise(p); err != nil {
			return err
		}
		w.Status, w.PublishedVersion, w.PublishedAt = StatusActive, w.PublishedVersion+1, &now
		if out, err = s.save(ctx, tx, p, w, now); err != nil {
			return err
		}
		if err := s.emitPublished(ctx, tx, p, out); err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, "published", out)
	})
	return out, err
}

// SetStatus archives a local definition or restores an archived one. Peers are
// told: workflow.archived when an active definition is archived,
// workflow.published again when one is restored.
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
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		w, err := s.local(ctx, tx, id, nil)
		if err != nil {
			return err
		}
		if w.Status == status {
			p.hospital(&w)
			out = w
			return nil
		}
		if status == StatusActive && w.PublishedVersion == 0 {
			return domain.Invalid("status", "This draft was never published; publish it instead")
		}
		was := w.Status
		w.Status = status
		if out, err = s.save(ctx, tx, p, w, now); err != nil {
			return err
		}
		action := "restored"
		switch {
		case status == StatusActive:
			err = s.emitPublished(ctx, tx, p, out)
		case was == StatusActive:
			action = "archived"
			err = s.emitArchived(ctx, tx, p, out)
		default:
			action = "archived"
		}
		if err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, action, out)
	})
	return out, err
}

// PublishActive sends every active local definition to its targets again, for
// peers that lost their copies (a demo reset on this node or theirs).
func (s *Service) PublishActive(ctx context.Context) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		list, err := s.d.Repo.ListWorkflows(ctx, tx)
		if err != nil {
			return err
		}
		for _, w := range list {
			if !w.Local() || w.Status != StatusActive {
				continue
			}
			if err := s.emitPublished(ctx, tx, p, w); err != nil {
				return fmt.Errorf("publish %s: %w", w.Code, err)
			}
		}
		return nil
	})
}

func (s *Service) local(ctx context.Context, tx domain.Tx, id uuid.UUID, version *int) (Workflow, error) {
	w, err := s.d.Repo.WorkflowForUpdate(ctx, tx, id)
	if err != nil {
		return Workflow{}, err
	}
	if !w.Local() {
		return Workflow{}, fmt.Errorf("workflow %s belongs to another hospital: %w", w.Code, domain.ErrForbidden)
	}
	if version != nil && *version != w.Version {
		return Workflow{}, fmt.Errorf("workflow %s is at version %d: %w", w.Code, w.Version, domain.ErrConflict)
	}
	return w, nil
}

func (s *Service) save(ctx context.Context, tx domain.Tx, p peers, w Workflow, now time.Time) (Workflow, error) {
	v, err := s.d.Repo.SaveWorkflow(ctx, tx, w, now)
	if err != nil {
		return Workflow{}, err
	}
	w.Version, w.UpdatedAt = v, now
	p.hospital(&w)
	return w, nil
}

func (s *Service) wrote(ctx context.Context, tx domain.Tx, a domain.Actor, now time.Time, action string, w Workflow) error {
	e := a.Entry(now, action, w.Label())
	e.ObjectType, e.ObjectID = "workflow", &w.ID
	if err := s.d.Audit.Record(ctx, tx, e); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventWorkflow, ID: w.ID})
}

func (w Workflow) draft() Draft {
	return Draft{
		Title: w.Title, Description: w.Description, Danger: w.Danger, Resource: w.Resource, ResourceType: w.ResourceType,
		Targets: w.Targets, NearestFirst: w.NearestFirst, MaxResponders: w.MaxResponders, Roles: w.Roles, Fields: w.Fields,
		ResponseMinutes: w.ResponseMinutes, Escalate: w.Escalate, EscalateTo: w.EscalateTo, NotifySMS: w.NotifySMS,
		Banner: w.Banner, Nodes: w.Nodes,
	}
}

// normalise trims d and checks it; targets must be active peers other than this node.
func (d *Draft) normalise(p peers) error {
	f := d.check()
	if len(d.Targets) == 0 {
		d.Targets = nil
	}
	for i, t := range d.Targets {
		h, ok := p.byID[t]
		if !ok || h.IsSelf || slices.Contains(d.Targets[:i], t) {
			f["targets"] = "Use other hospitals of the network, each once"
			break
		}
	}
	if len(f) > 0 {
		return &domain.ValidationError{Fields: f}
	}
	return nil
}

// check trims d and returns the problems with everything but its targets.
func (d *Draft) check() map[string]string {
	f := map[string]string{}
	d.Title, d.Description = strings.TrimSpace(d.Title), strings.TrimSpace(d.Description)
	d.Resource, d.EscalateTo = strings.TrimSpace(d.Resource), strings.TrimSpace(d.EscalateTo)
	switch {
	case d.Title == "":
		f["title"] = "Required"
	case len(d.Title) > MaxTitle:
		f["title"] = fmt.Sprintf("Use at most %d characters", MaxTitle)
	}
	if !slices.Contains(dangers, d.Danger) {
		f["danger"] = "Use low, medium, high or critical"
	}
	if !slices.Contains(resourceTypes, d.ResourceType) {
		f["resourceType"] = "Use bed, equipment, blood, pharmacy, records or staff"
	}
	if !slices.Contains(responders, d.MaxResponders) {
		f["maxResponders"] = "Use 1, 2, 3 or 5"
	}
	if d.ResponseMinutes < 1 || d.ResponseMinutes > MaxResponse {
		f["responseMinutes"] = fmt.Sprintf("Use 1 to %d minutes", MaxResponse)
	}
	if d.Banner && d.Danger != "critical" {
		f["banner"] = "Only critical workflows show a banner"
	}
	if d.Escalate && d.EscalateTo == "" {
		f["escalateTo"] = "Required when escalation is on"
	}
	roles := make([]string, 0, len(d.Roles))
	for _, r := range d.Roles {
		if r = strings.TrimSpace(r); r != "" && !slices.Contains(roles, r) {
			roles = append(roles, r)
		}
	}
	if len(roles) > MaxRoles {
		f["roles"] = fmt.Sprintf("Use at most %d roles", MaxRoles)
	}
	d.Roles = roles
	if msg := checkFields(d.Fields); msg != "" {
		f["fields"] = msg
	}
	if len(d.Nodes) > MaxNodes {
		f["nodes"] = fmt.Sprintf("Use at most %d blocks", MaxNodes)
	}
	for _, n := range d.Nodes {
		if n.ID == "" || !slices.Contains(nodeKinds, n.Kind) {
			f["nodes"] = "Each block needs an id and a known kind"
			break
		}
	}
	if d.Nodes == nil {
		d.Nodes = []Node{}
	}
	if d.Fields == nil {
		d.Fields = []Field{}
	}
	return f
}

func checkFields(fields []Field) string {
	if len(fields) > MaxFields {
		return fmt.Sprintf("Use at most %d fields", MaxFields)
	}
	seen := map[string]bool{}
	for i := range fields {
		fl := &fields[i]
		fl.ID, fl.Label = strings.TrimSpace(fl.ID), strings.TrimSpace(fl.Label)
		switch {
		case fl.ID == "" || fl.Label == "":
			return "Each field needs an id and a label"
		case seen[fl.ID]:
			return fmt.Sprintf("Field id %q is used twice", fl.ID)
		case !slices.Contains(fieldTypes, fl.Type):
			return "Use text, number, select or date fields"
		case fl.Type == "select" && len(fl.Options) == 0:
			return fmt.Sprintf("Field %q needs options", fl.Label)
		}
		if fl.Type != "select" {
			fl.Options = nil
		}
		seen[fl.ID] = true
	}
	return ""
}
