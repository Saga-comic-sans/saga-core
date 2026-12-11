package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/smallnest/langgraphgo/graph"
	"github.com/tmc/langchaingo/llms"

	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Request is one question for the agent.
type Request struct {
	Question  string
	History   []Message  // earlier turns of the thread, oldest first
	PatientID *uuid.UUID // the thread is about this patient
	Dept      string
	Actor     string
	Now       time.Time
	MaxSteps  int
}

// Answer is the agent's reply: text plus the rows and components it used.
type Answer struct {
	Text       string
	Sources    []Source
	Components []Component
}

// Agent is the compiled graph:
//
//	START → agent ──(tool calls?)──▶ tools ──▶ agent … ──(answer)──▶ END
//
// The agent node calls the model with every tool; the tools node runs the
// calls the model asked for (retrieval tools and show_<component> tools) and
// appends their results. The loop stops when the model answers in text or the
// step budget is spent.
type Agent struct {
	model    llms.Model
	tools    map[string]Tool
	defs     []llms.Tool
	runnable *graph.StateRunnable[agentState]
	newID    func() string
}

// agentState flows through the graph. turn is shared by pointer: tools add
// sources and components to it.
type agentState struct {
	Messages []llms.MessageContent
	Steps    int
	MaxSteps int
	Final    string
	turn     *turn
}

// turn collects what one question's tools produced.
type turn struct {
	mu         sync.Mutex
	req        Request
	records    Records
	newID      func() string
	sources    []Source
	seen       map[string]bool
	components []Component
}

func (t *turn) addSource(s Source) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if k := s.Kind + ":" + s.ID; !t.seen[k] {
		t.seen[k] = true
		t.sources = append(t.sources, s)
	}
}

func (t *turn) addComponent(c Component) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.components = append(t.components, c)
}

// NewAgent compiles the graph over model with the retrieval tools and one
// show_<type> tool per registered UI component. newID makes component ids.
func NewAgent(model llms.Model, newID func() string) (*Agent, error) {
	if model == nil {
		return nil, errors.New("assistant: nil model")
	}
	a := &Agent{model: model, tools: map[string]Tool{}, newID: newID}
	for _, t := range append(retrievalTools(), componentTools()...) {
		a.tools[t.Name] = t
		a.defs = append(a.defs, llms.Tool{Type: "function", Function: &llms.FunctionDefinition{
			Name: t.Name, Description: t.Description, Parameters: t.Parameters,
		}})
	}

	g := graph.NewStateGraph[agentState]()
	g.AddNode("agent", "ask the model for the next step", a.callModel)
	g.AddNode("tools", "run the tool calls of the last model message", a.runTools)
	g.SetEntryPoint("agent")
	g.AddConditionalEdge("agent", func(_ context.Context, s agentState) string {
		if len(pendingCalls(s.Messages)) > 0 {
			return "tools"
		}
		return graph.END
	})
	g.AddEdge("tools", "agent")
	r, err := g.Compile()
	if err != nil {
		return nil, fmt.Errorf("assistant: compile graph: %w", err)
	}
	a.runnable = r
	return a, nil
}

// Run answers one question against records.
func (a *Agent) Run(ctx context.Context, req Request, records Records) (Answer, error) {
	t := &turn{req: req, records: records, newID: a.newID, seen: map[string]bool{}}
	if req.MaxSteps <= 0 {
		req.MaxSteps = 6
	}
	out, err := a.runnable.Invoke(ctx, agentState{Messages: prompt(req), MaxSteps: req.MaxSteps, turn: t})
	if err != nil {
		return Answer{}, fmt.Errorf("assistant: %w", err)
	}
	text := strings.TrimSpace(out.Final)
	if text == "" {
		text = "I could not finish this answer. Try a narrower question."
	}
	return Answer{Text: text, Sources: t.sources, Components: t.components}, nil
}

// callModel is the agent node. On the last allowed step the tools are
// withheld so the model has to answer with what it has.
func (a *Agent) callModel(ctx context.Context, s agentState) (agentState, error) {
	s.Steps++
	opts := []llms.CallOption{llms.WithTemperature(0.2), llms.WithMaxTokens(1500)}
	if s.Steps < s.MaxSteps {
		opts = append(opts, llms.WithTools(a.defs))
	}
	resp, err := a.model.GenerateContent(ctx, s.Messages, opts...)
	if err != nil {
		return s, fmt.Errorf("model: %w", err)
	}
	if len(resp.Choices) == 0 {
		return s, errors.New("model: empty response")
	}
	c := resp.Choices[0]
	msg := llms.MessageContent{Role: llms.ChatMessageTypeAI}
	if txt := stripThinking(c.Content); txt != "" {
		msg.Parts = append(msg.Parts, llms.TextPart(txt))
	}
	for _, tc := range c.ToolCalls {
		msg.Parts = append(msg.Parts, tc)
	}
	s.Messages = append(s.Messages, msg)
	if len(c.ToolCalls) == 0 {
		s.Final = stripThinking(c.Content)
	}
	return s, nil
}

// runTools is the tools node. A failing tool does not stop the graph: its
// error goes back to the model as the tool result. Each result is its own
// tool message (the OpenAI-compatible API wants one per call).
func (a *Agent) runTools(ctx context.Context, s agentState) (agentState, error) {
	for _, call := range pendingCalls(s.Messages) {
		name, args := "", "{}"
		if call.FunctionCall != nil {
			name, args = call.FunctionCall.Name, call.FunctionCall.Arguments
		}
		var result string
		if tool, ok := a.tools[name]; !ok {
			result = errorResult(fmt.Errorf("unknown tool %q", name))
		} else if out, err := tool.Run(ctx, s.turn, json.RawMessage(args)); err != nil {
			if ctx.Err() != nil {
				return s, ctx.Err()
			}
			result = errorResult(err)
		} else {
			result = out
		}
		s.Messages = append(s.Messages, llms.MessageContent{
			Role:  llms.ChatMessageTypeTool,
			Parts: []llms.ContentPart{llms.ToolCallResponse{ToolCallID: call.ID, Name: name, Content: result}},
		})
	}
	return s, nil
}

// pendingCalls returns the tool calls of the last message when it is the
// model's and still has calls to run.
func pendingCalls(ms []llms.MessageContent) []llms.ToolCall {
	if len(ms) == 0 || ms[len(ms)-1].Role != llms.ChatMessageTypeAI {
		return nil
	}
	var calls []llms.ToolCall
	for _, p := range ms[len(ms)-1].Parts {
		if tc, ok := p.(llms.ToolCall); ok {
			calls = append(calls, tc)
		}
	}
	return calls
}

func errorResult(err error) string {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return string(b)
}

// thinking matches the reasoning block some models (Qwen3) put before the answer.
var thinking = regexp.MustCompile(`(?s)<think>.*?</think>`)

func stripThinking(s string) string {
	s = thinking.ReplaceAllString(s, "")
	if i := strings.Index(s, "</think>"); i >= 0 { // opening tag cut off
		s = s[i+len("</think>"):]
	}
	return strings.TrimSpace(s)
}

const systemPrompt = `You are SAGA Assistant, the clinical assistant of one hospital node in the SAGA hospital network.
Today is %s. The user is %s, working in the %s department.%s

Rules:
- Answer ONLY from data returned by your tools. Never invent patients, values, dates or treatments. If the tools return nothing, say so.
- Look data up with the tools before answering any question about patients or the hospital. Prefer one precise call over many.
- Patient ids are UUIDs returned by search_patients or list_patients; never guess one.
- Use a show_* tool when a visual helps: a form when the user wants to record or enter data, the vitals analysis for trends or "how is the patient doing", the image viewer for imaging. Mention the component briefly in your text; do not repeat its whole content.
- Be brief and clinical. Format: short paragraphs, "- " bullets and **bold** only (no headings, no tables).
- Flag critical values clearly. You support clinicians; you do not replace their judgement.`

// prompt builds the model's messages: system prompt, history, question.
func prompt(req Request) []llms.MessageContent {
	ctxLine := ""
	if req.PatientID != nil {
		ctxLine = fmt.Sprintf("\nThis conversation is about the patient with id %s: use it when the user says \"this patient\".", req.PatientID)
	}
	dept := req.Dept
	if dept == "" {
		dept = "current"
	}
	actor := req.Actor
	if actor == "" {
		actor = "a staff member"
	}
	ms := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, fmt.Sprintf(systemPrompt, req.Now.Format("Monday 2 January 2006"), actor, dept, ctxLine)),
	}
	for _, m := range req.History {
		role := llms.ChatMessageTypeHuman
		if m.Role == RoleAssistant {
			role = llms.ChatMessageTypeAI
		}
		ms = append(ms, llms.TextParts(role, m.Text))
	}
	return append(ms, llms.TextParts(llms.ChatMessageTypeHuman, req.Question))
}
