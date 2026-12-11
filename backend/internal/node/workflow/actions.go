package workflow

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Moments a step runs at.
const (
	OnLaunch = "launch" // launching hospital, when the run starts
	OnAccept = "accept" // hospital that accepts, in the same transaction as the answer
	OnFulfil = "fulfil" // launching hospital, when it marks the run fulfilled
)

// Step kinds.
const (
	StepResource = "resource"
	StepPatient  = "patient"
	StepNotify   = "notify"
	StepRow      = "row"
)

const maxActions = 20

// Action is a step that changes this node's data. Text fields may name run
// fields as {{fieldId}}; {{requester}} is the launching hospital's id.
type Action struct {
	ID       string `json:"id"`
	On       string `json:"on"`
	Kind     string `json:"kind"`
	Op       string `json:"op,omitempty"`
	Resource string `json:"resource,omitempty"`
	Patient  string `json:"patient,omitempty"`
	Field    string `json:"field,omitempty"`
	Table    string `json:"table,omitempty"`
	Row      string `json:"row,omitempty"`
	Value    string `json:"value,omitempty"`
	Role     string `json:"role,omitempty"`
	Message  string `json:"message,omitempty"`
}

// StepContext is what a step knows about the run that triggers it.
type StepContext struct {
	RunID     uuid.UUID
	Title     string
	Requester uuid.UUID  // launching hospital (peer id on this node)
	Launcher  *uuid.UUID // launching staff member, on the launching hospital only
}

// Steps carries out one step through the domain services and says what it did.
type Steps interface {
	Run(ctx context.Context, tx domain.Tx, a Action, c StepContext) (string, error)
}

var (
	moments       = []string{OnLaunch, OnAccept, OnFulfil}
	stepKinds     = []string{StepResource, StepPatient, StepNotify, StepRow}
	resourceOps   = []string{"status", "decrease", "increase", "lend"}
	patientOps    = []string{"status", "ward", "bed", "attending", "custom"}
	peerStepKinds = []string{StepResource, StepNotify} // what another hospital's workflow may do here
)

func validateActions(f map[string]string, w Workflow) {
	if !slices.Contains([]string{ScopeExternal, ScopeInternal, ScopeBoth}, w.Scope) {
		f["scope"] = "Use external, internal or both"
	}
	if len(w.Actions) > maxActions {
		f["actions"] = fmt.Sprintf("Use at most %d steps", maxActions)
	}
	for i, a := range w.Actions {
		key := fmt.Sprintf("actions[%d]", i)
		switch {
		case a.ID == "":
			f[key+".id"] = "Required"
		case !slices.Contains(moments, a.On):
			f[key+".on"] = "Use launch, accept or fulfil"
		case !slices.Contains(stepKinds, a.Kind):
			f[key+".kind"] = "Use resource, patient, notify or row"
		case a.Kind == StepResource && (a.Resource == "" || !slices.Contains(resourceOps, a.Op)):
			f[key] = "A resource step needs a resource code and an operation: status, decrease, increase or lend"
		case a.Kind == StepResource && a.Op == "lend" && a.On != OnAccept:
			f[key+".on"] = "Lending goes to the requester: run it on accept"
		case a.Kind == StepPatient && !slices.Contains(patientOps, a.Op):
			f[key+".op"] = "Use status, ward, bed, attending or custom"
		case a.Kind == StepPatient && a.Op == "custom" && a.Field == "":
			f[key+".field"] = "Name the custom column"
		case a.Kind == StepNotify && strings.TrimSpace(a.Message) == "":
			f[key+".message"] = "Required"
		case a.Kind == StepRow && (a.Table == "" || a.Field == "" || a.Row == ""):
			f[key] = "A row step needs a table, a column and a row id"
		case a.Kind == StepRow && !isUUID(a.Row):
			// Fixed when the workflow is defined: whoever launches it cannot aim it at another row.
			f[key+".row"] = "Use a fixed row id, not a run field"
		}
	}
}

func isUUID(s string) bool { _, err := uuid.Parse(s); return err == nil }

// hasRowStep reports whether a workflow changes table rows directly.
func hasRowStep(w Workflow) bool {
	return slices.ContainsFunc(w.Actions, func(a Action) bool { return a.Kind == StepRow })
}

// expand fills {{field}} and {{requester}} from the run.
func expand(s string, values map[string]string, requester uuid.UUID) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	s = strings.ReplaceAll(s, "{{requester}}", requester.String())
	for k, v := range values {
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
	}
	return s
}

// runSteps runs the workflow's steps for a moment, inside the caller's
// transaction: a failing step fails the launch, answer or fulfil, with the
// step named in the error. Steps of another hospital's workflow that would
// change patients or arbitrary rows here are skipped and logged.
func (s *Service) runSteps(ctx context.Context, tx domain.Tx, a domain.Actor, w Workflow, r Run, on string) error {
	for _, act := range w.Actions {
		if act.On != on {
			continue
		}
		if !w.Own() && !slices.Contains(peerStepKinds, act.Kind) {
			if err := s.log(ctx, tx, r.ID, "action_skipped", "", a.Name,
				fmt.Sprintf("Step %s (%s) skipped: a workflow of another hospital may not change %ss here", act.ID, act.Kind, act.Kind)); err != nil {
				return err
			}
			continue
		}
		if s.d.Steps == nil {
			return fmt.Errorf("step %s: steps are not available on this node: %w", act.ID, domain.ErrConflict)
		}
		e := act
		e.Resource, e.Patient, e.Value = expand(e.Resource, r.Values, r.FromPeerID), expand(e.Patient, r.Values, r.FromPeerID), expand(e.Value, r.Values, r.FromPeerID)
		e.Message = expand(e.Message, r.Values, r.FromPeerID) // Row stays the fixed id saved with the workflow
		if e.Kind == StepPatient && e.Patient == "" {
			e.Patient = r.Values["mrn"]
		}
		did, err := s.d.Steps.Run(ctx, tx, e, StepContext{RunID: r.ID, Title: r.Title, Requester: r.FromPeerID, Launcher: r.LaunchedBy})
		if err != nil {
			return fmt.Errorf("step %s (%s on %s): %w", act.ID, act.Kind, on, err)
		}
		if err := s.log(ctx, tx, r.ID, "action", "", a.Name, did); err != nil {
			return err
		}
		if act.Kind == StepRow {
			// The other steps audit through their domain service; a raw row change audits here.
			e := a.Entry(s.d.Clock.Now(), "workflow step: "+did, r.Title)
			e.ObjectType, e.ObjectID = "run", &r.ID
			if err := s.d.Audit.Record(ctx, tx, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// LogEntry is one line of a run's log on this node.
type LogEntry struct {
	ID       uuid.UUID
	RunID    uuid.UUID
	At       time.Time
	Kind     string
	Hospital string
	Actor    string
	Message  string
}

func (s *Service) log(ctx context.Context, tx domain.Tx, runID uuid.UUID, kind, hospital, actor, message string) error {
	return s.d.Repo.InsertRunEvent(ctx, tx, LogEntry{
		ID: s.d.IDs.New(), RunID: runID, At: s.d.Clock.Now(), Kind: kind, Hospital: hospital, Actor: actor, Message: message,
	})
}

// Log returns everything a run did on this node, oldest first.
func (s *Service) Log(ctx context.Context, runID uuid.UUID) ([]LogEntry, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	if _, err := s.d.Repo.RunForUpdate(ctx, nil, runID); err != nil {
		return nil, err
	}
	return s.d.Repo.ListRunEvents(ctx, nil, runID)
}
