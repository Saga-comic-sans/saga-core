package assistant

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"sync"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// UIComponent is one kind of UI component the agent can attach to an answer.
// The agent sees each registered component as a tool named show_<type>.
//
// To add a component:
//  1. write ui_<type>.go with a type implementing UIComponent;
//  2. write ui/<type>.html defining {{define "body"}} (the page around it,
//     styles, the resize and form bridge come from ui/base.html);
//  3. add it to uiComponents below.
//
// The web app renders any type it receives; it needs no change.
type UIComponent interface {
	Type() string               // snake_case: patient_form
	Description() string        // what it shows and when the model should use it
	Parameters() map[string]any // JSON schema of the tool arguments
	Build(ctx context.Context, env UIEnv, args json.RawMessage) (View, error)
}

// UIEnv is what a component may use to build its view.
type UIEnv struct {
	Records   Records
	Now       time.Time
	PatientID *uuid.UUID // the thread's patient, if any
}

// View is a built component: its title, the data its template renders, and
// the rows it shows (sources of the answer).
type View struct {
	Title   string
	Data    any
	Sources []Source
}

// uiComponents is the registry, in the order the model sees them.
var uiComponents = []UIComponent{
	patientForm{},
	vitalsAnalysis{},
	patientImages{},
}

// UIComponents returns the registered components.
func UIComponents() []UIComponent { return uiComponents }

// componentTools exposes each component as a show_<type> tool.
func componentTools() []Tool {
	tools := make([]Tool, 0, len(uiComponents))
	for _, c := range uiComponents {
		tools = append(tools, Tool{
			Name:        "show_" + c.Type(),
			Description: "Show a UI component to the user below your answer. " + c.Description(),
			Parameters:  c.Parameters(),
			Run: func(ctx context.Context, t *turn, raw json.RawMessage) (string, error) {
				comp, sources, err := BuildComponent(ctx, c, UIEnv{Records: t.records, Now: t.req.Now, PatientID: t.req.PatientID}, raw, t.newID())
				if err != nil {
					return "", err
				}
				for _, s := range sources {
					t.addSource(s)
				}
				t.addComponent(comp)
				return result(map[string]string{"shown": comp.Type, "title": comp.Title, "note": "The user now sees this component below your answer."})
			},
		})
	}
	return tools
}

// BuildComponent builds c and renders it as a full HTML document.
func BuildComponent(ctx context.Context, c UIComponent, env UIEnv, args json.RawMessage, id string) (Component, []Source, error) {
	v, err := c.Build(ctx, env, args)
	if err != nil {
		return Component{}, nil, err
	}
	html, err := Render(c.Type(), id, v)
	if err != nil {
		return Component{}, nil, err
	}
	return Component{ID: id, Type: c.Type(), Title: v.Title, HTML: html}, v.Sources, nil
}

//go:embed ui/*.html
var uiFiles embed.FS

var (
	tmplOnce sync.Once
	tmplSet  map[string]*template.Template
	tmplErr  error
)

var uiFuncs = template.FuncMap{
	"join": strings.Join,
	"date": func(t time.Time) string { return t.Format("2 Jan 2006") },
	"datetime": func(t time.Time) string {
		return t.Format("2 Jan 15:04")
	},
}

func templates() (map[string]*template.Template, error) {
	tmplOnce.Do(func() {
		base, err := template.New("base.html").Funcs(uiFuncs).ParseFS(uiFiles, "ui/base.html")
		if err != nil {
			tmplErr = fmt.Errorf("ui base: %w", err)
			return
		}
		tmplSet = map[string]*template.Template{}
		for _, c := range uiComponents {
			t, err := template.Must(base.Clone()).ParseFS(uiFiles, "ui/"+c.Type()+".html")
			if err != nil {
				tmplErr = fmt.Errorf("ui %s: %w", c.Type(), err)
				return
			}
			tmplSet[c.Type()] = t
		}
	})
	return tmplSet, tmplErr
}

// page is what ui/base.html renders.
type page struct {
	ID, Type, Title string
	Data            any
}

// Render renders the component typ as a self-contained HTML document.
func Render(typ, id string, v View) (string, error) {
	set, err := templates()
	if err != nil {
		return "", err
	}
	t, ok := set[typ]
	if !ok {
		return "", fmt.Errorf("ui: unknown component %q", typ)
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, "base.html", page{ID: id, Type: typ, Title: v.Title, Data: v.Data}); err != nil {
		return "", fmt.Errorf("ui %s: %w", typ, err)
	}
	return b.String(), nil
}

// ---------------------------------------------------------------- helpers for components

var patientIDParam = str("Patient id (UUID). Omit to use the patient of the conversation.")

// componentPatient loads the patient named by the patient_id argument, or the
// thread's patient when the argument is empty.
func componentPatient(ctx context.Context, env UIEnv, raw json.RawMessage) (Patient, error) {
	var args struct {
		PatientID string `json:"patient_id"`
	}
	if err := decode(raw, &args); err != nil {
		return Patient{}, err
	}
	var id uuid.UUID
	switch s := strings.TrimSpace(args.PatientID); {
	case s != "":
		var err error
		if id, err = uuid.Parse(s); err != nil {
			return Patient{}, errors.New("patient_id is not a valid patient id; find it with search_patients first")
		}
	case env.PatientID != nil:
		id = *env.PatientID
	default:
		return Patient{}, errors.New("patient_id is required: find the patient with search_patients first")
	}
	p, err := env.Records.PatientSummary(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return Patient{}, errors.New("no patient with this id on this node")
	}
	return p, err
}
