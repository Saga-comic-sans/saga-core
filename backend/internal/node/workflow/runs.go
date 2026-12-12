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
	RunQueued    = "queued"
	RunPending   = "pending"
	RunAccepted  = "accepted"
	RunDeclined  = "declined"
	RunFulfilled = "fulfilled"
	RunExpired   = "expired"
	RunEscalated = "escalated"
	RunCancelled = "cancelled"
)

// Run is one launch of a workflow. The launching hospital and every target
// keep their own row under the same id.
type Run struct {
	ID              uuid.UUID
	WorkflowID      uuid.UUID
	WorkflowVersion int
	FromPeerID      uuid.UUID
	ToPeerIDs       []uuid.UUID
	WaitingPeerIDs  []uuid.UUID // nearest first: asked one by one on declines
	Internal        bool        // this hospital's executors are asked too
	LaunchedBy      *uuid.UUID
	Title           string
	Detail          string
	Danger          string
	Values          map[string]string
	Status          string
	DueAt           time.Time
	CreatedAt       time.Time
	Outgoing        bool
	Responder       string
	RespondedAt     *time.Time
	Note            string
}

// Response is one target's answer.
type Response struct {
	RunID      uuid.UUID
	PeerID     uuid.UUID
	Decision   string
	Reason     string
	Responder  string
	AnsweredAt time.Time
}

// Closed is a run the deadline job expired or escalated.
type Closed struct {
	ID         uuid.UUID
	Title      string
	Status     string
	LaunchedBy *uuid.UUID
	Outgoing   bool
	EscalateTo string
}

func (s *Service) ListRequests(ctx context.Context) ([]Run, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	return s.d.Repo.ListRuns(ctx, nil)
}

// Execute launches an active workflow. External scope asks the chosen targets
// (all allowed hospitals when none are chosen) through the outbox, so a run
// waits there while a target is unreachable; internal scope asks this
// hospital's executors; both does the two. Launch steps run in the same
// transaction.
func (s *Service) Execute(ctx context.Context, id uuid.UUID, values map[string]string, targets []uuid.UUID) (Run, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Run{}, err
	}
	now := s.d.Clock.Now()
	var out Run
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		w, err := s.d.Repo.Workflow(ctx, tx, id)
		if err != nil {
			return err
		}
		if w.Status != StatusActive {
			return domain.Invalid("status", "Only active workflows can be launched")
		}
		if err := s.requireExecutor(ctx, tx, a, w, false); err != nil {
			return err
		}
		vals, err := checkValues(w.Fields, values)
		if err != nil {
			return err
		}
		var peers []Peer
		if w.asksPeers() {
			allowed := w.Targets
			if !w.Own() {
				allowed = nil
			}
			if peers, err = s.targetNodes(ctx, tx, allowed); err != nil {
				return err
			}
			if peers, err = pick(peers, targets); err != nil {
				return err
			}
		} else if len(targets) > 0 {
			return domain.Invalid("targets", "An internal workflow is not sent to other hospitals")
		}
		self, err := s.d.Repo.SelfPeer(ctx, tx)
		if err != nil {
			return err
		}
		out = Run{
			ID: s.d.IDs.New(), WorkflowID: w.ID, WorkflowVersion: w.PublishedVersion, FromPeerID: self.ID,
			LaunchedBy: &a.StaffID, Title: w.Title, Detail: summary(w.Fields, vals), Danger: w.Danger, Values: vals,
			Status: RunPending, DueAt: now.Add(time.Duration(w.ResponseMinutes) * time.Minute), CreatedAt: now, Outgoing: true,
			Internal: w.asksSelf(),
		}
		ask, wait := stage(self, peers, w.NearestFirst, w.MaxResponders)
		nodes := make([]string, len(ask))
		for i, p := range ask {
			out.ToPeerIDs = append(out.ToPeerIDs, p.ID)
			nodes[i] = p.NodeID
		}
		for _, p := range wait {
			out.WaitingPeerIDs = append(out.WaitingPeerIDs, p.ID)
		}
		if err := s.d.Repo.InsertRun(ctx, tx, out); err != nil {
			return err
		}
		launched := fmt.Sprintf("Launched %s v%d", w.Code, w.PublishedVersion)
		if out.Detail != "" {
			launched += ": " + out.Detail
		}
		if err := s.log(ctx, tx, out.ID, "launched", "", a.Name, launched); err != nil {
			return err
		}
		if out.Internal {
			who := "this hospital's executors"
			if len(w.Roles) > 0 {
				who = strings.Join(w.Roles, ", ") + " of this hospital"
			}
			if err := s.log(ctx, tx, out.ID, "sent", "", "", "Asked "+who); err != nil {
				return err
			}
			if err := s.d.Notifier.Notify(ctx, tx, domain.Notice{
				Kind: domain.NoticeRequest, Title: "To answer: " + w.Title, Body: out.Detail, Href: "/workflows", RunID: &out.ID,
			}); err != nil {
				return err
			}
		}
		for _, p := range ask {
			if err := s.log(ctx, tx, out.ID, "sent", p.Name, "", "Sent; delivered as soon as "+p.Name+" is reachable"); err != nil {
				return err
			}
		}
		if len(wait) > 0 {
			names := make([]string, len(wait))
			for i, p := range wait {
				names[i] = p.Name
			}
			if err := s.log(ctx, tx, out.ID, "waiting", "", "", "Nearest first: asked next on a decline, in order: "+strings.Join(names, ", ")); err != nil {
				return err
			}
		}
		if len(nodes) > 0 {
			wire, err := s.wire(ctx, tx, w)
			if err != nil {
				return err
			}
			if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
				Type: EventRunCreated, Aggregate: "run", AggregateID: out.ID, To: nodes,
				Data: runCreated{Run: wireRun(out, nodes), Workflow: wire},
			}); err != nil {
				return err
			}
		}
		if err := s.runSteps(ctx, tx, a, w, out, OnLaunch); err != nil {
			return err
		}
		e := a.Entry(now, "launched", fmt.Sprintf("%s %s to %d hospital(s)", w.Code, w.Title, len(nodes)))
		e.ObjectType, e.ObjectID = "run", &out.ID
		if err := s.d.Audit.Record(ctx, tx, e); err != nil {
			return err
		}
		return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: out.ID})
	})
	return out, err
}

// pick keeps the chosen targets, which must all be allowed.
func pick(allowed []Peer, chosen []uuid.UUID) ([]Peer, error) {
	if len(chosen) == 0 {
		if len(allowed) == 0 {
			return nil, domain.Invalid("targets", "No hospital of the network can receive this request")
		}
		return allowed, nil
	}
	byID := map[uuid.UUID]Peer{}
	for _, p := range allowed {
		byID[p.ID] = p
	}
	out := make([]Peer, 0, len(chosen))
	seen := map[uuid.UUID]bool{}
	for _, id := range chosen {
		p, ok := byID[id]
		if !ok {
			return nil, domain.Invalid("targets", "This workflow cannot be sent to one of the chosen hospitals")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, p)
		}
	}
	return out, nil
}

// Respond records this hospital's answer: to a run another hospital sent
// (the answer goes back to it), or to an internal run launched here. Declining
// needs a note; accepting runs the workflow's accept steps here, in the same
// transaction.
func (s *Service) Respond(ctx context.Context, id uuid.UUID, decision, note string) (Run, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Run{}, err
	}
	note = strings.TrimSpace(note)
	switch {
	case decision != RunAccepted && decision != RunDeclined:
		return Run{}, domain.Invalid("status", "Use accepted or declined")
	case decision == RunDeclined && note == "":
		return Run{}, domain.Invalid("note", "Give a reason to decline")
	case len(note) > maxValueLen:
		return Run{}, domain.Invalid("note", fmt.Sprintf("Use at most %d characters", maxValueLen))
	}
	now := s.d.Clock.Now()
	var out Run
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		r, err := s.d.Repo.RunForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.Outgoing && !r.Internal {
			return fmt.Errorf("run %s was launched here; only its targets answer: %w", id, domain.ErrConflict)
		}
		if r.Status != RunPending && r.Status != RunQueued && r.Status != RunEscalated {
			return fmt.Errorf("run %s is %s: %w", id, r.Status, domain.ErrConflict)
		}
		w, err := s.d.Repo.Workflow(ctx, tx, r.WorkflowID)
		if err != nil {
			return err
		}
		if err := s.requireExecutor(ctx, tx, a, w, decision == RunAccepted); err != nil {
			return err
		}
		self, err := s.d.Repo.SelfPeer(ctx, tx)
		if err != nil {
			return err
		}
		if done, err := s.d.Repo.Answered(ctx, tx, id, self.ID); err != nil || done {
			if err == nil {
				err = fmt.Errorf("run %s: this hospital already answered: %w", id, domain.ErrConflict)
			}
			return err
		}
		if err := s.d.Repo.UpsertResponse(ctx, tx, Response{
			RunID: id, PeerID: self.ID, Decision: decision, Reason: note, Responder: a.Name, AnsweredAt: now,
		}); err != nil {
			return err
		}
		line := map[string]string{RunAccepted: "Accepted here", RunDeclined: "Declined here"}[decision]
		if note != "" {
			line += ": " + note
		}
		if err := s.log(ctx, tx, id, decision, "", a.Name, line); err != nil {
			return err
		}
		if decision == RunAccepted {
			if err := s.runSteps(ctx, tx, a, w, r, OnAccept); err != nil {
				return err
			}
		}
		status := decision
		if r.Outgoing {
			// Internal: this hospital is one of the asked; settle the run here.
			if status, err = s.settle(ctx, tx, r, w, decision, now); err != nil {
				return err
			}
		} else {
			if err := s.d.Repo.SetRunStatus(ctx, tx, id, decision, now); err != nil {
				return err
			}
			from, err := s.d.Repo.PeersByIDs(ctx, tx, []uuid.UUID{r.FromPeerID})
			if err != nil {
				return err
			}
			if len(from) == 0 {
				return fmt.Errorf("run %s: requester left the network: %w", id, domain.ErrConflict)
			}
			if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
				Type: EventRunResponded, Aggregate: "run", AggregateID: id, To: []string{from[0].NodeID},
				Data: runResponded{RunID: id, Decision: decision, Note: note, Responder: a.Name, AnsweredAt: now},
			}); err != nil {
				return err
			}
		}
		e := a.Entry(now, decision, r.Title)
		e.ObjectType, e.ObjectID = "run", &id
		if err := s.d.Audit.Record(ctx, tx, e); err != nil {
			return err
		}
		r.Status, r.Responder, r.RespondedAt, r.Note = status, a.Name, &now, note
		out = r
		return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: id})
	})
	return out, err
}

// settle works out a launched run's status after one more answer: asks the
// next hospital on a decline (nearest first), stops asking once enough
// accepted, and returns the status it set.
func (s *Service) settle(ctx context.Context, tx domain.Tx, r Run, w Workflow, decision string, now time.Time) (string, error) {
	accepted, declined, err := s.d.Repo.ResponseCounts(ctx, tx, r.ID)
	if err != nil {
		return "", err
	}
	done := r.Status == RunFulfilled || r.Status == RunCancelled
	asked := len(r.ToPeerIDs)
	if r.Internal {
		asked++
	}
	if !done && decision == RunDeclined && accepted < w.MaxResponders {
		more, err := s.askNext(ctx, tx, r, w, now)
		if err != nil {
			return "", err
		}
		if more {
			asked++
		}
	}
	if !done && accepted >= w.MaxResponders {
		if err := s.cancelRest(ctx, tx, r.ID, now); err != nil {
			return "", err
		}
	}
	status := r.Status
	switch {
	case done:
	case accepted > 0:
		status = RunAccepted
	case declined >= asked:
		status = RunDeclined
	}
	if status != r.Status {
		if err := s.d.Repo.SetRunStatus(ctx, tx, r.ID, status, now); err != nil {
			return "", err
		}
	}
	return status, nil
}

// Fulfil closes an accepted outgoing run, tells the hospitals that accepted
// and runs the fulfil steps.
func (s *Service) Fulfil(ctx context.Context, id uuid.UUID) (Run, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Run{}, err
	}
	now := s.d.Clock.Now()
	var out Run
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		r, err := s.d.Repo.RunForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if !r.Outgoing {
			return fmt.Errorf("run %s was launched by another hospital: %w", id, domain.ErrForbidden)
		}
		if r.Status != RunAccepted {
			return fmt.Errorf("run %s is %s, not accepted: %w", id, r.Status, domain.ErrConflict)
		}
		w, err := s.d.Repo.Workflow(ctx, tx, r.WorkflowID)
		if err != nil {
			return err
		}
		if err := s.requireExecutor(ctx, tx, a, w, false); err != nil {
			return err // fulfil runs the workflow's fulfil steps: executors only, like launch and answer
		}
		if err := s.d.Repo.SetRunStatus(ctx, tx, id, RunFulfilled, now); err != nil {
			return err
		}
		if err := s.log(ctx, tx, id, "fulfilled", "", a.Name, "Marked fulfilled"); err != nil {
			return err
		}
		nodes, err := s.d.Repo.AcceptedPeers(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(nodes) > 0 {
			if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
				Type: EventRunFulfilled, Aggregate: "run", AggregateID: id, To: nodes,
				Data: runFulfilled{RunID: id, At: now},
			}); err != nil {
				return err
			}
		}
		if err := s.cancelRest(ctx, tx, id, now); err != nil {
			return err
		}
		if err := s.runSteps(ctx, tx, a, w, r, OnFulfil); err != nil {
			return err
		}
		e := a.Entry(now, "fulfilled", r.Title)
		e.ObjectType, e.ObjectID = "run", &id
		if err := s.d.Audit.Record(ctx, tx, e); err != nil {
			return err
		}
		r.Status = RunFulfilled
		out = r
		return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: id})
	})
	return out, err
}

// CloseOverdue expires runs past their deadline, escalating those whose
// workflow says so, and tells who must act. It returns how many it closed.
func (s *Service) CloseOverdue(ctx context.Context) (int, error) {
	total := 0
	for {
		var n int
		err := s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			closed, err := s.d.Repo.CloseOverdueRuns(ctx, tx, s.d.Clock.Now())
			if err != nil {
				return err
			}
			n = len(closed)
			for _, c := range closed {
				line := "Deadline passed without an answer: expired"
				if c.Status == RunEscalated {
					line = "Deadline passed without an answer: escalated to " + c.EscalateTo
				}
				if err := s.log(ctx, tx, c.ID, c.Status, "", "", line); err != nil {
					return err
				}
				if n, ok := overdueNotice(c); ok {
					if err := s.d.Notifier.Notify(ctx, tx, n); err != nil {
						return err
					}
				}
				if err := s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: c.ID}); err != nil {
					return err
				}
			}
			return nil
		})
		total += n
		if err != nil || n < closeBatch {
			return total, err
		}
	}
}

// closeBatch matches the LIMIT of CloseOverdueRuns.
const closeBatch = 200

// overdueNotice tells who must act on a run past its deadline: the launcher
// when it expired, the whole hospital (its director, the coordinator role)
// when it escalated, and the whole target hospital when it still waits for
// its answer.
func overdueNotice(c Closed) (domain.Notice, bool) {
	id := c.ID
	n := domain.Notice{Kind: domain.NoticeRequest, Href: "/workflows", RunID: &id}
	switch {
	case c.Outgoing && c.Status == RunEscalated:
		n.Kind, n.Title, n.Body = domain.NoticeAlert, "Escalated: "+c.Title, "Nobody answered in time; escalated to "+c.EscalateTo+"."
	case c.Outgoing:
		n.StaffID, n.Title, n.Body = c.LaunchedBy, "No answer: "+c.Title, "Nobody answered in time; the request expired."
	case c.Status == RunEscalated:
		n.Kind, n.Title, n.Body = domain.NoticeAlert, "Still waiting for your answer: "+c.Title, "The deadline passed and the request was escalated. Answer it now."
	default:
		return n, false
	}
	return n, true
}

// cancelRest stops a run for the hospitals that have not answered: nobody
// else is asked and those asked are told to drop it.
func (s *Service) cancelRest(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	if err := s.d.Repo.ClearWaitingPeers(ctx, tx, id); err != nil {
		return err
	}
	nodes, err := s.d.Repo.UnansweredPeers(ctx, tx, id)
	if err != nil || len(nodes) == 0 {
		return err
	}
	peers, err := s.d.Repo.PeersByNodes(ctx, tx, nodes)
	if err != nil {
		return err
	}
	names := make([]string, len(peers))
	for i, p := range peers {
		names[i] = p.Name
	}
	if err := s.log(ctx, tx, id, "cancelled", "", "", "No more answers needed; told "+strings.Join(names, ", ")); err != nil {
		return err
	}
	_, err = s.d.Events.Emit(ctx, tx, domain.PeerEvent{
		Type: EventRunCancelled, Aggregate: "run", AggregateID: id, To: nodes, Data: runFulfilled{RunID: id, At: now},
	})
	return err
}
