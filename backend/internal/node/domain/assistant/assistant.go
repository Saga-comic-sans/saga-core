// Package assistant is the assistant module: a retrieval-augmented chat agent
// over this node's database. The agent is a LangGraph state graph (model node
// ↔ tool node) on langchaingo; it fetches data only through tools backed by
// fixed, parameterised queries (no vector store, no model-written SQL), and it
// can attach UI components (HTML forms, analyses, image viewers) to an answer.
//
// Layout:
//
//	assistant.go   types, the repository it needs, the Service (threads, Ask)
//	agent.go       the graph: agent node, tools node, the loop between them
//	tools.go       retrieval tools (search_patients, get_patient, ...)
//	ui.go          the UI component registry and the HTML renderer
//	ui_*.go        one file per component; its template is ui/<type>.html
package assistant

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Message roles.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Source is a row an answer used, shown next to it (kind: patient, resource, hospital, request).
type Source struct {
	Kind, ID, Label, Sub string
}

// Component is one rendered UI component of an answer.
type Component struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	HTML  string `json:"html"`
}

// Message is one turn of a thread.
type Message struct {
	ID         uuid.UUID
	Role       string
	Text       string
	Sources    []Source
	Components []Component
	At         time.Time
}

// Thread is one conversation of a staff member. It never leaves the node.
type Thread struct {
	ID        uuid.UUID
	StaffID   uuid.UUID
	Title     string
	PatientID *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
	Messages  []Message
}

// Patient is what the tools read about a patient.
type Patient struct {
	ID                                       uuid.UUID
	MRN, FirstName, LastName, Sex, BloodType string
	DOB                                      time.Time
	Allergies                                []string
	DepartmentID, Department, Ward, Bed      string
	Status, Reason, DiagnosisCode, Diagnosis string
	AdmittedAt                               time.Time
}

// Name is the patient's full name.
func (p Patient) Name() string { return p.FirstName + " " + p.LastName }

// Age is the patient's age in whole years at now.
func (p Patient) Age(now time.Time) int {
	y := now.Year() - p.DOB.Year()
	if now.YearDay() < p.DOB.YearDay() {
		y--
	}
	return y
}

// Source returns the patient as an answer source.
func (p Patient) Source() Source {
	sub := "MRN " + p.MRN
	if p.Ward != "" {
		sub += " · " + p.Ward
	}
	return Source{Kind: "patient", ID: p.ID.String(), Label: p.Name(), Sub: sub}
}

// Vital is one measurement (value is text: "120/80", "38.2").
type Vital struct {
	Label, Value, Unit, Range, State string
	TakenAt                          time.Time
}

// Medication is an active prescription.
type Medication struct {
	Name, Dose, Frequency, PrescribedBy string
	Since                               time.Time
}

// CensusRow counts current patients of one department in one status.
type CensusRow struct {
	DepartmentID, Department, Status string
	Patients                         int
}

// Records is the read-only clinical data the tools and the UI components fetch.
type Records interface {
	FindPatients(ctx context.Context, query string, limit int) ([]Patient, error)
	PatientSummary(ctx context.Context, id uuid.UUID) (Patient, error)
	PatientVitals(ctx context.Context, patientID uuid.UUID, limit int) ([]Vital, error) // newest first
	PatientMedications(ctx context.Context, patientID uuid.UUID) ([]Medication, error)
	PatientsInStatus(ctx context.Context, status string, departmentID *string, limit int) ([]Patient, error)
	Census(ctx context.Context) ([]CensusRow, error)
}

// Repo is what the assistant module needs from storage.
type Repo interface {
	Records
	ListThreads(ctx context.Context, tx domain.Tx, staffID uuid.UUID) ([]Thread, error) // without messages
	Thread(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID) (Thread, error)    // with messages
	InsertThread(ctx context.Context, tx domain.Tx, t Thread) error
	TouchThread(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error
	RenameThread(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID, title string, at time.Time) error // ErrNotFound when not the member's
	DeleteThread(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID) error                             // ErrNotFound when not the member's
	InsertMessage(ctx context.Context, tx domain.Tx, threadID uuid.UUID, m Message) error
}

// Config tunes the module.
type Config struct {
	Timeout  time.Duration // one question, every step included
	MaxSteps int           // model calls per question (tool rounds + the answer)
	History  int           // earlier messages sent back to the model
}

// Service runs the assistant use cases.
type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	clock domain.Clock
	ids   domain.IDs
	agent *Agent // nil: no language model on this node
	cfg   Config
}

// NewService wires the assistant module; agent may be nil.
func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, ids domain.IDs, agent *Agent, cfg Config) *Service {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 90 * time.Second
	}
	if cfg.MaxSteps <= 0 {
		cfg.MaxSteps = 6
	}
	if cfg.History <= 0 {
		cfg.History = 20
	}
	return &Service{txr: txr, repo: repo, audit: audit, clock: clock, ids: ids, agent: agent, cfg: cfg}
}

// ListThreads returns the member's threads, newest first, without messages.
func (s *Service) ListThreads(ctx context.Context) ([]Thread, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.ListThreads(ctx, nil, a.StaffID)
}

// GetThread returns one of the member's threads with its messages.
func (s *Service) GetThread(ctx context.Context, id uuid.UUID) (Thread, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Thread{}, err
	}
	return s.repo.Thread(ctx, nil, id, a.StaffID)
}

// RenameThread renames one of the member's threads.
func (s *Service) RenameThread(ctx context.Context, id uuid.UUID, title string) (Thread, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Thread{}, err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return Thread{}, domain.Invalid("title", "Required")
	}
	if utf8.RuneCountInString(title) > 120 {
		return Thread{}, domain.Invalid("title", "Use at most 120 characters")
	}
	if err := s.repo.RenameThread(ctx, nil, id, a.StaffID, title, s.clock.Now()); err != nil {
		return Thread{}, err
	}
	return s.repo.Thread(ctx, nil, id, a.StaffID)
}

// DeleteThread deletes one of the member's threads and its messages.
func (s *Service) DeleteThread(ctx context.Context, id uuid.UUID) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	return s.repo.DeleteThread(ctx, nil, id, a.StaffID)
}

// AskInput is one question.
type AskInput struct {
	Question  string
	ThreadID  *uuid.UUID // nil: a new thread
	PatientID *uuid.UUID // context of a new thread
	Dept      string     // the member's current department
}

// maxQuestion bounds a question, in characters.
const maxQuestion = 4000

// NoModelAnswer is the answer when the node has no language model.
const NoModelAnswer = "The assistant has no language model on this node yet. An administrator sets GRID_API_KEY to turn it on."

// Ask answers a question in a thread (a new one when ThreadID is nil) and
// returns the thread with the question and the answer appended. The model
// runs outside any transaction; the two messages, and an audit row when the
// answer cites patients, are written in one.
func (s *Service) Ask(ctx context.Context, in AskInput) (Thread, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Thread{}, err
	}
	q := strings.TrimSpace(in.Question)
	switch {
	case q == "":
		return Thread{}, domain.Invalid("question", "Required")
	case utf8.RuneCountInString(q) > maxQuestion:
		return Thread{}, domain.Invalid("question", "Use at most 4000 characters")
	case strings.TrimSpace(in.Dept) == "":
		return Thread{}, domain.Invalid("dept", "Required")
	}

	var t Thread
	isNew := in.ThreadID == nil
	if isNew {
		now := s.clock.Now()
		t = Thread{ID: s.ids.New(), StaffID: a.StaffID, Title: titleFor(q), PatientID: in.PatientID, CreatedAt: now, UpdatedAt: now}
	} else if t, err = s.repo.Thread(ctx, nil, *in.ThreadID, a.StaffID); err != nil {
		return Thread{}, err
	}
	asked := s.clock.Now()

	ans := Answer{Text: NoModelAnswer}
	if s.agent != nil {
		actx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
		defer cancel()
		ans, err = s.agent.Run(actx, Request{
			Question: q, History: lastN(t.Messages, s.cfg.History), PatientID: t.PatientID,
			Dept: in.Dept, Actor: a.Name, Now: asked, MaxSteps: s.cfg.MaxSteps,
		}, s.repo)
		if err != nil {
			return Thread{}, err
		}
	}

	answered := s.clock.Now()
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if isNew {
			if err := s.repo.InsertThread(ctx, tx, t); err != nil {
				return err
			}
		}
		if err := s.repo.InsertMessage(ctx, tx, t.ID, Message{ID: s.ids.New(), Role: RoleUser, Text: q, At: asked}); err != nil {
			return err
		}
		if err := s.repo.InsertMessage(ctx, tx, t.ID, Message{
			ID: s.ids.New(), Role: RoleAssistant, Text: ans.Text, Sources: ans.Sources, Components: ans.Components, At: answered,
		}); err != nil {
			return err
		}
		if err := s.repo.TouchThread(ctx, tx, t.ID, answered); err != nil {
			return err
		}
		if names := patientNames(ans.Sources); names != "" {
			e := a.Entry(answered, "asked the assistant about", names)
			e.ObjectType, e.ObjectID = "assistant_thread", &t.ID
			return s.audit.Record(ctx, tx, e)
		}
		return nil
	})
	if err != nil {
		return Thread{}, err
	}
	return s.repo.Thread(ctx, nil, t.ID, a.StaffID)
}

// titleFor makes a thread title from its first question.
func titleFor(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	if utf8.RuneCountInString(q) <= 60 {
		return q
	}
	r := []rune(q)[:57]
	return strings.TrimSpace(string(r)) + "…"
}

func lastN(ms []Message, n int) []Message {
	if len(ms) <= n {
		return ms
	}
	return ms[len(ms)-n:]
}

func patientNames(src []Source) string {
	var names []string
	for _, s := range src {
		if s.Kind == "patient" {
			names = append(names, s.Label)
		}
	}
	return strings.Join(names, ", ")
}
