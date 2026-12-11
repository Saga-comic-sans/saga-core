package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// patientForm is the form component (mockup): a data-entry form for one
// patient, prefilled with the latest values as hints. Submitting does not
// write anything: the values come back into the chat as a user message.
// A form is a declarative formSpec, so a new form is one entry in forms.
type patientForm struct{}

// field is one input of a form.
type field struct {
	Name, Label, Type, Unit, Hint string // Type: number, text, textarea, select
	Min, Max, Step                string
	Options                       []string
	Required                      bool
	Wide                          bool // spans the whole row
}

type formSpec struct {
	Title, Submit string
	Fields        []field
}

var forms = map[string]formSpec{
	"vitals": {
		Title: "Record vitals", Submit: "Save vitals",
		Fields: []field{
			{Name: "heart_rate", Label: "Heart rate", Type: "number", Unit: "bpm", Min: "20", Max: "250", Step: "1", Required: true},
			{Name: "bp_systolic", Label: "Blood pressure, systolic", Type: "number", Unit: "mmHg", Min: "40", Max: "260", Step: "1", Required: true},
			{Name: "bp_diastolic", Label: "Blood pressure, diastolic", Type: "number", Unit: "mmHg", Min: "20", Max: "180", Step: "1", Required: true},
			{Name: "spo2", Label: "SpO2", Type: "number", Unit: "%", Min: "50", Max: "100", Step: "1"},
			{Name: "temperature", Label: "Temperature", Type: "number", Unit: "°C", Min: "30", Max: "44", Step: "0.1"},
			{Name: "resp_rate", Label: "Respiratory rate", Type: "number", Unit: "/min", Min: "4", Max: "60", Step: "1"},
			{Name: "note", Label: "Note", Type: "textarea", Wide: true},
		},
	},
	"clinical_note": {
		Title: "Clinical note", Submit: "Save note",
		Fields: []field{
			{Name: "section", Label: "Section", Type: "select", Options: []string{"Clinical notes", "Plan", "Handover", "Discharge"}, Required: true},
			{Name: "severity", Label: "Priority", Type: "select", Options: []string{"Routine", "Watch", "Urgent"}},
			{Name: "text", Label: "Note", Type: "textarea", Required: true, Wide: true},
		},
	},
}

func formNames() []string {
	names := make([]string, 0, len(forms))
	for n := range forms {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (patientForm) Type() string { return "patient_form" }

func (patientForm) Description() string {
	return "A data-entry form for one patient (vitals or a clinical note). Use it when the user wants to record, enter or update data. It is a mockup: what the user submits comes back to you as a message, nothing is saved."
}

func (patientForm) Parameters() map[string]any {
	return object(map[string]any{
		"patient_id": patientIDParam,
		"form":       map[string]any{"type": "string", "enum": formNames(), "description": "Which form (default vitals)"},
	}, "form")
}

// formView is what ui/patient_form.html renders.
type formView struct {
	Form    string
	Spec    formSpec
	Patient Patient
	Age     int
	Latest  map[string]string // field name -> latest recorded value, shown as placeholder
}

func (patientForm) Build(ctx context.Context, env UIEnv, raw json.RawMessage) (View, error) {
	var args struct {
		Form string `json:"form"`
	}
	if err := decode(raw, &args); err != nil {
		return View{}, err
	}
	if args.Form == "" {
		args.Form = "vitals"
	}
	spec, ok := forms[args.Form]
	if !ok {
		return View{}, fmt.Errorf("form must be one of %s", strings.Join(formNames(), ", "))
	}
	p, err := componentPatient(ctx, env, raw)
	if err != nil {
		return View{}, err
	}
	latest := map[string]string{}
	if args.Form == "vitals" {
		vitals, err := env.Records.PatientVitals(ctx, p.ID, 50)
		if err != nil {
			return View{}, err
		}
		for _, v := range vitals { // newest first
			for name, nums := range vitalFields(v) {
				if _, done := latest[name]; !done {
					latest[name] = nums
				}
			}
		}
	}
	return View{
		Title:   spec.Title + " · " + p.Name(),
		Data:    formView{Form: args.Form, Spec: spec, Patient: p, Age: p.Age(env.Now), Latest: latest},
		Sources: []Source{p.Source()},
	}, nil
}

// vitalFields maps a recorded vital onto the vitals form's field names.
func vitalFields(v Vital) map[string]string {
	nums := numbers(v.Value)
	if len(nums) == 0 {
		return nil
	}
	f := func(x float64) string { return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", x), "0"), ".") }
	switch l := strings.ToLower(v.Label); {
	case strings.Contains(l, "heart") || strings.Contains(l, "pulse"):
		return map[string]string{"heart_rate": f(nums[0])}
	case strings.Contains(l, "pressure") || l == "bp":
		if len(nums) > 1 {
			return map[string]string{"bp_systolic": f(nums[0]), "bp_diastolic": f(nums[1])}
		}
		return map[string]string{"bp_systolic": f(nums[0])}
	case strings.Contains(l, "spo2") || strings.Contains(l, "saturation"):
		return map[string]string{"spo2": f(nums[0])}
	case strings.Contains(l, "temp"):
		return map[string]string{"temperature": f(nums[0])}
	case strings.Contains(l, "resp"):
		return map[string]string{"resp_rate": f(nums[0])}
	}
	return nil
}
