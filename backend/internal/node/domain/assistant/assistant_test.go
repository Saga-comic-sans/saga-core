package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmc/langchaingo/llms"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

var now = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

// ---------------------------------------------------------------- fakes

// scriptedModel answers with the next scripted step on each call and records
// what it was sent. A step is either tool calls or a final text.
type scriptedModel struct {
	mu    sync.Mutex
	steps []llms.ContentChoice
	calls [][]llms.MessageContent
	tools []int // tools offered per call
}

func (m *scriptedModel) GenerateContent(_ context.Context, ms []llms.MessageContent, opts ...llms.CallOption) (*llms.ContentResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var o llms.CallOptions
	for _, opt := range opts {
		opt(&o)
	}
	m.calls = append(m.calls, append([]llms.MessageContent(nil), ms...))
	m.tools = append(m.tools, len(o.Tools))
	if len(m.steps) == 0 {
		return nil, errors.New("script exhausted")
	}
	c := m.steps[0]
	m.steps = m.steps[1:]
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{&c}}, nil
}

func (m *scriptedModel) Call(context.Context, string, ...llms.CallOption) (string, error) {
	return "", errors.New("not used")
}

func call(id, name string, args any) llms.ToolCall {
	b, _ := json.Marshal(args)
	return llms.ToolCall{ID: id, Type: "function", FunctionCall: &llms.FunctionCall{Name: name, Arguments: string(b)}}
}

// memory is an in-memory Repo, TxRunner and Auditor.
type memory struct {
	patients []Patient
	vitals   map[uuid.UUID][]Vital // newest first
	meds     map[uuid.UUID][]Medication
	threads  map[uuid.UUID]*Thread
	audits   []domain.AuditEntry
}

func newMemory() *memory {
	p := Patient{
		ID: uuid.New(), MRN: "0042-7781", FirstName: "Karim", LastName: "Benali", Sex: "M", DOB: time.Date(1961, 3, 14, 0, 0, 0, 0, time.UTC),
		Allergies: []string{"Penicillin"}, DepartmentID: "cardiology", Department: "Cardiology", Ward: "Cardio B", Bed: "12",
		Status: "critical", Diagnosis: "NSTEMI",
	}
	m := &memory{patients: []Patient{p}, vitals: map[uuid.UUID][]Vital{}, meds: map[uuid.UUID][]Medication{}, threads: map[uuid.UUID]*Thread{}}
	for i := 0; i < 8; i++ { // newest first
		at := now.Add(-time.Duration(i*6) * time.Hour)
		state := "watch"
		if i == 0 {
			state = "critical"
		}
		m.vitals[p.ID] = append(m.vitals[p.ID],
			Vital{Label: "Heart rate", Value: []string{"132", "128", "121", "117", "112", "108", "104", "100"}[i], Unit: "bpm", Range: "60–100", State: state, TakenAt: at},
			Vital{Label: "Blood pressure", Value: "165/98", Unit: "mmHg", State: "watch", TakenAt: at},
		)
	}
	m.meds[p.ID] = []Medication{{Name: "Aspirin", Dose: "75 mg", Frequency: "once daily", PrescribedBy: "Dr. Haddad", Since: now.AddDate(0, 0, -4)}}
	return m
}

func (m *memory) FindPatients(_ context.Context, q string, limit int) ([]Patient, error) {
	var out []Patient
	for _, p := range m.patients {
		l := strings.ToLower(q)
		if p.MRN == q || strings.HasPrefix(strings.ToLower(p.LastName), l) || strings.HasPrefix(strings.ToLower(p.FirstName), l) {
			out = append(out, p)
		}
	}
	return out[:min(len(out), limit)], nil
}

func (m *memory) PatientSummary(_ context.Context, id uuid.UUID) (Patient, error) {
	for _, p := range m.patients {
		if p.ID == id {
			return p, nil
		}
	}
	return Patient{}, domain.ErrNotFound
}

func (m *memory) PatientVitals(_ context.Context, id uuid.UUID, limit int) ([]Vital, error) {
	v := m.vitals[id]
	return v[:min(len(v), limit)], nil
}

func (m *memory) PatientMedications(_ context.Context, id uuid.UUID) ([]Medication, error) {
	return m.meds[id], nil
}

func (m *memory) PatientsInStatus(_ context.Context, status string, _ *string, _ int) ([]Patient, error) {
	var out []Patient
	for _, p := range m.patients {
		if p.Status == status {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memory) Census(context.Context) ([]CensusRow, error) {
	return []CensusRow{{DepartmentID: "cardiology", Department: "Cardiology", Status: "critical", Patients: 1}}, nil
}

func (m *memory) ListThreads(_ context.Context, _ domain.Tx, staff uuid.UUID) ([]Thread, error) {
	var out []Thread
	for _, t := range m.threads {
		if t.StaffID == staff {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (m *memory) Thread(_ context.Context, _ domain.Tx, id, staff uuid.UUID) (Thread, error) {
	t, ok := m.threads[id]
	if !ok || t.StaffID != staff {
		return Thread{}, domain.ErrNotFound
	}
	return *t, nil
}

func (m *memory) InsertThread(_ context.Context, _ domain.Tx, t Thread) error {
	m.threads[t.ID] = &t
	return nil
}

func (m *memory) TouchThread(_ context.Context, _ domain.Tx, id uuid.UUID, at time.Time) error {
	m.threads[id].UpdatedAt = at
	return nil
}

func (m *memory) RenameThread(_ context.Context, _ domain.Tx, id, staff uuid.UUID, title string, _ time.Time) error {
	t, ok := m.threads[id]
	if !ok || t.StaffID != staff {
		return domain.ErrNotFound
	}
	t.Title = title
	return nil
}

func (m *memory) DeleteThread(_ context.Context, _ domain.Tx, id, staff uuid.UUID) error {
	t, ok := m.threads[id]
	if !ok || t.StaffID != staff {
		return domain.ErrNotFound
	}
	delete(m.threads, id)
	return nil
}

func (m *memory) InsertMessage(_ context.Context, _ domain.Tx, id uuid.UUID, msg Message) error {
	m.threads[id].Messages = append(m.threads[id].Messages, msg)
	return nil
}

func (m *memory) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	return fn(ctx, nil)
}

func (m *memory) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	m.audits = append(m.audits, e)
	return nil
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return now }

type newIDs struct{}

func (newIDs) New() uuid.UUID { return uuid.New() }

func actorCtx() (context.Context, uuid.UUID) {
	staff := uuid.New()
	return domain.WithActor(context.Background(), domain.Actor{StaffID: staff, Name: "Dr. Test"}), staff
}

func service(t *testing.T, m *memory, model llms.Model) *Service {
	t.Helper()
	var agent *Agent
	if model != nil {
		var err error
		if agent, err = NewAgent(model, func() string { return uuid.New().String() }); err != nil {
			t.Fatal(err)
		}
	}
	return NewService(m, m, m, fixedClock{}, newIDs{}, agent, Config{})
}

// ---------------------------------------------------------------- tests

func TestAskRunsToolsAndAttachesComponents(t *testing.T) {
	t.Parallel()
	m := newMemory()
	pid := m.patients[0].ID.String()
	model := &scriptedModel{steps: []llms.ContentChoice{
		{ToolCalls: []llms.ToolCall{call("c1", "search_patients", map[string]string{"query": "Benali"})}},
		{Content: "<think>plan</think>", ToolCalls: []llms.ToolCall{
			call("c2", "get_patient", map[string]string{"patient_id": pid}),
			call("c3", "show_vitals_analysis", map[string]any{"patient_id": pid, "days": 7}),
		}},
		{Content: "<think>done</think>**Karim Benali** is critical: heart rate 132 bpm."},
	}}
	ctx, _ := actorCtx()
	th, err := service(t, m, model).Ask(ctx, AskInput{Question: "How is Mr Benali doing?", Dept: "cardiology"})
	if err != nil {
		t.Fatal(err)
	}
	if len(th.Messages) != 2 || th.Messages[0].Role != RoleUser || th.Messages[1].Role != RoleAssistant {
		t.Fatalf("messages = %+v, want the question then the answer", th.Messages)
	}
	ans := th.Messages[1]
	if ans.Text != "**Karim Benali** is critical: heart rate 132 bpm." {
		t.Errorf("text = %q (thinking must be stripped)", ans.Text)
	}
	if len(ans.Sources) != 1 || ans.Sources[0].ID != pid {
		t.Errorf("sources = %+v, want the patient once", ans.Sources)
	}
	if len(ans.Components) != 1 || ans.Components[0].Type != "vitals_analysis" || !strings.Contains(ans.Components[0].HTML, "<svg") {
		t.Errorf("components = %+v, want one vitals analysis with a chart", ans.Components)
	}
	if len(m.audits) != 1 || m.audits[0].Target != "Karim Benali" {
		t.Errorf("audits = %+v, want one entry citing the patient", m.audits)
	}
	// Each tool result is its own message, answered by id, after the model's call message.
	last := model.calls[2]
	tail := last[len(last)-2:]
	for i, want := range []string{"c2", "c3"} {
		r, ok := tail[i].Parts[0].(llms.ToolCallResponse)
		if tail[i].Role != llms.ChatMessageTypeTool || len(tail[i].Parts) != 1 || !ok || r.ToolCallID != want {
			t.Errorf("tool message %d = %+v, want one response to %s", i, tail[i], want)
		}
	}
}

func TestToolErrorsGoBackToTheModel(t *testing.T) {
	t.Parallel()
	m := newMemory()
	model := &scriptedModel{steps: []llms.ContentChoice{
		{ToolCalls: []llms.ToolCall{call("c1", "get_patient", map[string]string{"patient_id": "not-an-id"}), call("c2", "drop_tables", nil)}},
		{Content: "I could not find that patient."},
	}}
	ctx, _ := actorCtx()
	th, err := service(t, m, model).Ask(ctx, AskInput{Question: "Patient x?", Dept: "icu"})
	if err != nil {
		t.Fatal(err)
	}
	sent := model.calls[1]
	for _, msg := range sent[len(sent)-2:] {
		if r := msg.Parts[0].(llms.ToolCallResponse); !strings.Contains(r.Content, `"error"`) {
			t.Errorf("tool result %q, want an error for the model", r.Content)
		}
	}
	if len(m.audits) != 0 || len(th.Messages[1].Sources) != 0 {
		t.Errorf("no patient was read: audits %v, sources %v", m.audits, th.Messages[1].Sources)
	}
}

func TestStepBudgetWithholdsToolsOnTheLastStep(t *testing.T) {
	t.Parallel()
	m := newMemory()
	loop := llms.ContentChoice{ToolCalls: []llms.ToolCall{call("c", "hospital_census", map[string]string{})}}
	model := &scriptedModel{steps: []llms.ContentChoice{loop, loop, {Content: "Census: 1 critical patient."}}}
	agent, err := NewAgent(model, func() string { return "x" })
	if err != nil {
		t.Fatal(err)
	}
	ans, err := agent.Run(context.Background(), Request{Question: "census", Now: now, MaxSteps: 3}, newMemory())
	if err != nil {
		t.Fatal(err)
	}
	if ans.Text != "Census: 1 critical patient." || len(model.calls) != 3 {
		t.Fatalf("answer %q after %d calls", ans.Text, len(model.calls))
	}
	if model.tools[0] == 0 || model.tools[2] != 0 {
		t.Errorf("tools offered per call = %v, want none on the last", model.tools)
	}
	_ = m
}

func TestAskWithoutModel(t *testing.T) {
	t.Parallel()
	m := newMemory()
	ctx, staff := actorCtx()
	svc := service(t, m, nil)
	th, err := svc.Ask(ctx, AskInput{Question: "  Which patients are critical?  ", Dept: "icu"})
	if err != nil {
		t.Fatal(err)
	}
	if th.Messages[1].Text != NoModelAnswer || th.Title != "Which patients are critical?" || th.StaffID != staff {
		t.Fatalf("thread = %+v", th)
	}
	// Another member cannot read, rename or delete it.
	other := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New()})
	if _, err := svc.GetThread(other, th.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("other member get: %v, want not found", err)
	}
	if err := svc.DeleteThread(other, th.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("other member delete: %v, want not found", err)
	}
}

func TestAskValidates(t *testing.T) {
	t.Parallel()
	ctx, _ := actorCtx()
	svc := service(t, newMemory(), nil)
	for _, in := range []AskInput{{Question: " ", Dept: "icu"}, {Question: "x", Dept: ""}, {Question: strings.Repeat("a", 4001), Dept: "icu"}} {
		if _, err := svc.Ask(ctx, in); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Ask(%.20q, %q) = %v, want validation", in.Question, in.Dept, err)
		}
	}
	if _, err := svc.Ask(context.Background(), AskInput{Question: "x", Dept: "icu"}); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Errorf("no actor: %v", err)
	}
}

func TestTitleFor(t *testing.T) {
	t.Parallel()
	if got := titleFor(strings.Repeat("word ", 30)); len([]rune(got)) > 60 || !strings.HasSuffix(got, "…") {
		t.Errorf("long title %q", got)
	}
}
