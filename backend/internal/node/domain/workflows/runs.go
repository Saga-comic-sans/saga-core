package workflows

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Run statuses. Expired is never stored: a pending run past its due time is
// shown as expired.
const (
	RunPending   = "pending"
	RunAccepted  = "accepted"
	RunDeclined  = "declined"
	RunFulfilled = "fulfilled"
	RunExpired   = "expired"
)

// Directions of a request as this node sees it.
const (
	Incoming = "incoming"
	Outgoing = "outgoing"
)

// Limits on requests.
const (
	ListRunsLimit = 200
	MaxValue      = 2000
	MaxNote       = 2000
)

// Response is one hospital's answer to a run.
type Response struct {
	PeerID     uuid.UUID
	Decision   string
	Reason     string
	Responder  string
	AnsweredAt time.Time
}

// Run is a launched workflow. The launching node and every target hold a row
// with the same id; FromPeerID is the launching node.
type Run struct {
	ID              uuid.UUID
	WorkflowID      uuid.UUID
	WorkflowVersion int
	FromPeerID      uuid.UUID
	ToPeerIDs       []uuid.UUID
	LaunchedBy      *uuid.UUID
	Title           string
	Detail          string
	Danger          string
	Values          map[string]string
	Status          string
	DueAt           time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	MaxResponders   int
	Version         int
	// Responses are ordered by answer time.
	Responses []Response
}

// accepted returns the accepts that count: the first MaxResponders.
func (r Run) accepted() []Response {
	var out []Response
	for _, a := range r.Responses {
		if a.Decision == RunAccepted && len(out) < r.MaxResponders {
			out = append(out, a)
		}
	}
	return out
}

func (r Run) response(peer uuid.UUID) *Response {
	for i := range r.Responses {
		if r.Responses[i].PeerID == peer {
			return &r.Responses[i]
		}
	}
	return nil
}

// Request is a run as this node shows it.
type Request struct {
	Run
	Direction   string
	Shown       string
	Responder   *string
	RespondedAt *time.Time
	Note        string
}

func (r Run) view(self uuid.UUID, now time.Time) Request {
	q := Request{Run: r, Direction: Incoming, Shown: r.Status}
	if r.FromPeerID == self {
		q.Direction = Outgoing
	}
	if r.Status == RunPending && !now.Before(r.DueAt) {
		q.Shown = RunExpired
	}
	var shown *Response
	switch {
	case q.Direction == Incoming:
		shown = r.response(self)
	case len(r.accepted()) > 0:
		a := r.accepted()[0]
		shown = &a
	case r.Status == RunDeclined && len(r.Responses) > 0:
		shown = &r.Responses[len(r.Responses)-1]
	}
	if shown != nil {
		q.Responder, q.RespondedAt, q.Note = &shown.Responder, &shown.AnsweredAt, shown.Reason
	}
	return q
}

// Requests lists the newest incoming and outgoing requests.
func (s *Service) Requests(ctx context.Context) ([]Request, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	p, err := s.peers(ctx, nil)
	if err != nil {
		return nil, err
	}
	runs, err := s.d.Repo.ListRuns(ctx, nil, ListRunsLimit)
	if err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	out := make([]Request, len(runs))
	for i, r := range runs {
		out[i] = r.view(p.self.ID, now)
	}
	return out, nil
}

// Launch is what the launch dialog sends.
type Launch struct {
	Values  map[string]string
	Targets []uuid.UUID
}

// Launch starts a run of a local active definition and sends it to its targets.
func (s *Service) Launch(ctx context.Context, workflowID uuid.UUID, in Launch) (Request, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Request{}, err
	}
	now := s.d.Clock.Now()
	var out Request
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		w, err := s.d.Repo.Workflow(ctx, tx, workflowID)
		if err != nil {
			return err
		}
		switch {
		case !w.Local():
			return fmt.Errorf("workflow %s belongs to another hospital: %w", w.Code, domain.ErrForbidden)
		case w.Status != StatusActive:
			return fmt.Errorf("workflow %s is %s, not active: %w", w.Code, w.Status, domain.ErrConflict)
		}
		values, f := checkValues(w.Fields, in.Values)
		targets, msg := launchTargets(p, w, in.Targets)
		if msg != "" {
			f["targets"] = msg
		}
		if len(f) > 0 {
			return &domain.ValidationError{Fields: f}
		}
		run := Run{
			ID: s.d.IDs.New(), WorkflowID: w.ID, WorkflowVersion: w.PublishedVersion, FromPeerID: p.self.ID,
			ToPeerIDs: targets, LaunchedBy: &a.StaffID, Title: w.Title, Danger: w.Danger, Values: values,
			Detail: fmt.Sprintf("%s · sent to %d hospital%s", w.Code, len(targets), plural(len(targets))),
			Status: RunPending, DueAt: now.Add(time.Duration(w.ResponseMinutes) * time.Minute), CreatedAt: now,
			UpdatedAt: now, MaxResponders: w.MaxResponders, Version: 1,
		}
		if _, err := s.d.Repo.InsertRun(ctx, tx, run); err != nil {
			return err
		}
		to := make([]string, len(targets))
		for i, t := range targets {
			to[i] = p.byID[t].Node
		}
		if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
			Type: TypeRunCreated, Aggregate: aggregateRun, AggregateID: run.ID, To: to,
			Data: RunCreatedData{
				RunID: run.ID, Title: run.Title, Detail: run.Detail, Danger: run.Danger, Values: run.Values, Targets: to,
				MaxResponders: run.MaxResponders, DueAt: run.DueAt.UTC(), CreatedAt: now.UTC(), LaunchedBy: a.Name,
				Workflow: publishedData(p, w),
			},
		}); err != nil {
			return err
		}
		if err := s.runAudit(ctx, tx, a.Entry(now, "launched", fmt.Sprintf("%s to %d hospital%s", w.Label(), len(to), plural(len(to)))), run); err != nil {
			return err
		}
		out = run.view(p.self.ID, now)
		return nil
	})
	return out, err
}

// launchTargets returns the peers a run goes to: the chosen ones, which must be
// among the definition's targets, or all of those.
func launchTargets(p peers, w Workflow, chosen []uuid.UUID) ([]uuid.UUID, string) {
	allowed := w.Targets
	if allowed == nil {
		for id, h := range p.byID {
			if !h.IsSelf {
				allowed = append(allowed, id)
			}
		}
		slices.SortFunc(allowed, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	}
	allowed = slices.DeleteFunc(slices.Clone(allowed), func(id uuid.UUID) bool { h, ok := p.byID[id]; return !ok || h.IsSelf })
	if len(chosen) == 0 {
		if len(allowed) == 0 {
			return nil, "No hospital of the network to send this request to"
		}
		return allowed, ""
	}
	var out []uuid.UUID
	for _, c := range chosen {
		if !slices.Contains(allowed, c) {
			return nil, "Choose among the hospitals this workflow targets"
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, ""
}

// checkValues checks the launch form against the definition's fields and
// returns the trimmed, non-empty values.
func checkValues(fields []Field, in map[string]string) (map[string]string, map[string]string) {
	out, f := map[string]string{}, map[string]string{}
	byID := map[string]Field{}
	for _, fl := range fields {
		byID[fl.ID] = fl
	}
	for k := range in {
		if _, ok := byID[k]; !ok {
			f["values."+k] = "Not a field of this workflow"
		}
	}
	for _, fl := range fields {
		v := strings.TrimSpace(in[fl.ID])
		key := "values." + fl.ID
		switch {
		case v == "":
			if fl.Required {
				f[key] = "Required"
			}
			continue
		case len(v) > MaxValue:
			f[key] = fmt.Sprintf("Use at most %d characters", MaxValue)
		case fl.Type == "number":
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				f[key] = "Use a number"
			}
		case fl.Type == "date":
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				f[key] = "Use a date (YYYY-MM-DD)"
			}
		case fl.Type == "select":
			if !slices.Contains(fl.Options, v) {
				f[key] = "Use one of the options"
			}
		}
		out[fl.ID] = v
	}
	return out, f
}

// ApplyCreated stores a run another node launched towards this one, with the
// definition it carries (ADR-007), and tells this node's staff.
func (s *Service) ApplyCreated(ctx context.Context, tx domain.Tx, origin string, raw []byte) error {
	d, err := decode[RunCreatedData](raw, TypeRunCreated)
	if err != nil {
		return err
	}
	if d.RunID == uuid.Nil || strings.TrimSpace(d.Title) == "" || !slices.Contains(dangers, d.Danger) ||
		d.DueAt.IsZero() || !slices.Contains(responders, d.MaxResponders) {
		return domain.Invalid("data", "run.created needs a run id, a title, a danger level, a due time and 1, 2, 3 or 5 responders")
	}
	p, err := s.peers(ctx, tx)
	if err != nil {
		return err
	}
	if !slices.Contains(d.Targets, p.self.Node) {
		return domain.Invalid("data", "run.created is not addressed to this node")
	}
	w, err := s.storeReceived(ctx, tx, p, origin, d.Workflow)
	if err != nil {
		return err
	}
	from := p.byNode[origin]
	targets := []uuid.UUID{}
	for _, n := range d.Targets {
		if h, ok := p.byNode[n]; ok {
			targets = append(targets, h.ID)
		}
	}
	values := d.Values
	if values == nil {
		values = map[string]string{}
	}
	run := Run{
		ID: d.RunID, WorkflowID: w.ID, WorkflowVersion: d.Workflow.PublishedVersion, FromPeerID: from.ID, ToPeerIDs: targets,
		Title: d.Title, Detail: d.Detail, Danger: d.Danger, Values: values, Status: RunPending, DueAt: d.DueAt,
		CreatedAt: d.CreatedAt, UpdatedAt: s.d.Clock.Now(), MaxResponders: d.MaxResponders, Version: 1,
	}
	if run.CreatedAt.IsZero() {
		run.CreatedAt = run.UpdatedAt
	}
	inserted, err := s.d.Repo.InsertRun(ctx, tx, run)
	if err != nil || !inserted {
		return err
	}
	if err := s.d.Notifier.Notify(ctx, tx, domain.Notice{
		Kind: domain.NoticeRequest, Title: from.Name + " needs an answer: " + run.Title,
		Body: fmt.Sprintf("%s request. Answer by %s.", titleCase(run.Danger), run.DueAt.UTC().Format("15:04 UTC")),
		Href: "/workflows?tab=incoming", RunID: &run.ID,
	}); err != nil {
		return err
	}
	return s.runAudit(ctx, tx, system(s.d.Clock.Now(), "received", run.Title+" from "+from.Name), run)
}

// Respond records this node's answer to an incoming request and sends it back.
func (s *Service) Respond(ctx context.Context, id uuid.UUID, decision, note string) (Request, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Request{}, err
	}
	note = strings.TrimSpace(note)
	switch {
	case decision != RunAccepted && decision != RunDeclined:
		return Request{}, domain.Invalid("status", "Use accepted or declined")
	case decision == RunDeclined && note == "":
		return Request{}, domain.Invalid("note", "Required to decline")
	case len(note) > MaxNote:
		return Request{}, domain.Invalid("note", fmt.Sprintf("Use at most %d characters", MaxNote))
	}
	now := s.d.Clock.Now()
	var out Request
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		run, err := s.d.Repo.RunForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case run.FromPeerID == p.self.ID:
			return fmt.Errorf("request %s was sent by this hospital: %w", id, domain.ErrForbidden)
		case run.Status != RunPending:
			return fmt.Errorf("request %s is already %s: %w", id, run.Status, domain.ErrConflict)
		case !now.Before(run.DueAt):
			return fmt.Errorf("request %s is past its answer time: %w", id, domain.ErrConflict)
		}
		from, ok := p.byID[run.FromPeerID]
		if !ok {
			return fmt.Errorf("the hospital that sent request %s left the network: %w", id, domain.ErrConflict)
		}
		resp := Response{PeerID: p.self.ID, Decision: decision, Reason: note, Responder: a.Name, AnsweredAt: now}
		if ok, err := s.d.Repo.InsertRunResponse(ctx, tx, run.ID, resp); err != nil {
			return err
		} else if !ok {
			return fmt.Errorf("request %s was already answered: %w", id, domain.ErrConflict)
		}
		run.Responses = append(run.Responses, resp)
		run.Status = decision
		if run.Version, err = s.d.Repo.SaveRunStatus(ctx, tx, run, now); err != nil {
			return err
		}
		if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
			Type: TypeRunAnswered, Aggregate: aggregateRun, AggregateID: run.ID, To: []string{from.Node},
			Data: RunAnsweredData{RunID: run.ID, Decision: decision, Reason: note, Responder: a.Name, AnsweredAt: now.UTC()},
		}); err != nil {
			return err
		}
		if err := s.runAudit(ctx, tx, a.Entry(now, decision, run.Title+" from "+from.Name), run); err != nil {
			return err
		}
		out = run.view(p.self.ID, now)
		return nil
	})
	return out, err
}

// ApplyAnswered records a target's answer to a request this node sent and
// tells the person who launched it.
func (s *Service) ApplyAnswered(ctx context.Context, tx domain.Tx, origin string, raw []byte) error {
	d, err := decode[RunAnsweredData](raw, TypeRunAnswered)
	if err != nil {
		return err
	}
	if d.RunID == uuid.Nil || (d.Decision != RunAccepted && d.Decision != RunDeclined) ||
		(d.Decision == RunDeclined && strings.TrimSpace(d.Reason) == "") || strings.TrimSpace(d.Responder) == "" || d.AnsweredAt.IsZero() {
		return domain.Invalid("data", "run.answered needs a run id, accepted or declined (with a reason), a responder and a time")
	}
	p, err := s.peers(ctx, tx)
	if err != nil {
		return err
	}
	from, ok := p.byNode[origin]
	if !ok || from.IsSelf {
		return fmt.Errorf("answer from %q: unknown peer: %w", origin, domain.ErrNotFound)
	}
	run, err := s.d.Repo.RunForUpdate(ctx, tx, d.RunID)
	if err != nil {
		if errorsIsNotFound(err) {
			return nil
		}
		return err
	}
	if run.FromPeerID != p.self.ID || !slices.Contains(run.ToPeerIDs, from.ID) {
		return domain.Invalid("data", "run.answered from a hospital this request was not sent to")
	}
	resp := Response{PeerID: from.ID, Decision: d.Decision, Reason: d.Reason, Responder: d.Responder, AnsweredAt: d.AnsweredAt}
	inserted, err := s.d.Repo.InsertRunResponse(ctx, tx, run.ID, resp)
	if err != nil || !inserted {
		return err
	}
	before := len(run.accepted())
	run.Responses = append(run.Responses, resp)
	slices.SortStableFunc(run.Responses, func(a, b Response) int { return a.AnsweredAt.Compare(b.AnsweredAt) })
	now := s.d.Clock.Now()
	if next := runStatus(run); next != run.Status {
		run.Status = next
		if run.Version, err = s.d.Repo.SaveRunStatus(ctx, tx, run, now); err != nil {
			return err
		}
	}
	verb := "declined"
	body := run.Title + ": " + d.Reason
	if d.Decision == RunAccepted {
		verb, body = "accepted", run.Title+" · "+d.Responder
		if len(run.accepted()) == before {
			body += fmt.Sprintf(" (the first %d to accept already answered)", run.MaxResponders)
		}
	}
	if run.LaunchedBy != nil {
		if err := s.d.Notifier.Notify(ctx, tx, domain.Notice{
			StaffID: run.LaunchedBy, Kind: domain.NoticeRequest, Title: from.Name + " " + verb + " your request",
			Body: body, Href: "/workflows?tab=outgoing", RunID: &run.ID,
		}); err != nil {
			return err
		}
	}
	return s.runAudit(ctx, tx, system(now, verb, run.Title+" by "+from.Name), run)
}

// runStatus is the status of an outgoing run from its answers.
func runStatus(r Run) string {
	if r.Status != RunPending && r.Status != RunDeclined {
		return r.Status
	}
	if len(r.accepted()) > 0 {
		return RunAccepted
	}
	declined := 0
	for _, a := range r.Responses {
		if a.Decision == RunDeclined {
			declined++
		}
	}
	if declined > 0 && declined >= len(r.ToPeerIDs) {
		return RunDeclined
	}
	return r.Status
}

// Fulfil marks an accepted outgoing request fulfilled and tells the hospitals
// whose accept counted.
func (s *Service) Fulfil(ctx context.Context, id uuid.UUID) (Request, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Request{}, err
	}
	now := s.d.Clock.Now()
	var out Request
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.peers(ctx, tx)
		if err != nil {
			return err
		}
		run, err := s.d.Repo.RunForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case run.FromPeerID != p.self.ID:
			return fmt.Errorf("request %s was sent by another hospital: %w", id, domain.ErrForbidden)
		case run.Status != RunAccepted:
			return fmt.Errorf("request %s is %s, not accepted: %w", id, run.Status, domain.ErrConflict)
		}
		run.Status = RunFulfilled
		if run.Version, err = s.d.Repo.SaveRunStatus(ctx, tx, run, now); err != nil {
			return err
		}
		var to []string
		for _, r := range run.accepted() {
			if h, ok := p.byID[r.PeerID]; ok && !h.IsSelf {
				to = append(to, h.Node)
			}
		}
		if len(to) > 0 {
			if _, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{
				Type: TypeRunFulfilled, Aggregate: aggregateRun, AggregateID: run.ID, To: to,
				Data: RunFulfilledData{RunID: run.ID, FulfilledAt: now.UTC()},
			}); err != nil {
				return err
			}
		}
		if err := s.runAudit(ctx, tx, a.Entry(now, "fulfilled", run.Title), run); err != nil {
			return err
		}
		out = run.view(p.self.ID, now)
		return nil
	})
	return out, err
}

// ApplyFulfilled marks this node's accepted copy of a request fulfilled.
func (s *Service) ApplyFulfilled(ctx context.Context, tx domain.Tx, origin string, raw []byte) error {
	d, err := decode[RunFulfilledData](raw, TypeRunFulfilled)
	if err != nil {
		return err
	}
	if d.RunID == uuid.Nil {
		return domain.Invalid("data", "run.fulfilled needs a run id")
	}
	p, err := s.peers(ctx, tx)
	if err != nil {
		return err
	}
	from, ok := p.byNode[origin]
	if !ok || from.IsSelf {
		return fmt.Errorf("run.fulfilled from %q: unknown peer: %w", origin, domain.ErrNotFound)
	}
	run, err := s.d.Repo.RunForUpdate(ctx, tx, d.RunID)
	if err != nil {
		if errorsIsNotFound(err) {
			return nil
		}
		return err
	}
	if run.FromPeerID != from.ID {
		return domain.Invalid("data", "run.fulfilled from a hospital that did not send this request")
	}
	if run.Status != RunAccepted {
		return nil
	}
	now := s.d.Clock.Now()
	run.Status = RunFulfilled
	if run.Version, err = s.d.Repo.SaveRunStatus(ctx, tx, run, now); err != nil {
		return err
	}
	return s.runAudit(ctx, tx, system(now, "fulfilled", run.Title+" for "+from.Name), run)
}

func (s *Service) runAudit(ctx context.Context, tx domain.Tx, e domain.AuditEntry, r Run) error {
	e.ObjectType, e.ObjectID = "run", &r.ID
	if err := s.d.Audit.Record(ctx, tx, e); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: r.ID})
}

func system(at time.Time, action, target string) domain.AuditEntry {
	return domain.AuditEntry{ActorName: "System", Action: action, Target: target, At: at}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
