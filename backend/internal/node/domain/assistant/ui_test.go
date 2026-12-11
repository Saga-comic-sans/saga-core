package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestEveryComponentRenders(t *testing.T) {
	t.Parallel()
	m := newMemory()
	pid := m.patients[0].ID
	env := UIEnv{Records: m, Now: now, PatientID: &pid} // no patient_id argument: the thread's patient
	seen := map[string]bool{}
	for _, c := range UIComponents() {
		if seen[c.Type()] {
			t.Fatalf("component type %s registered twice", c.Type())
		}
		seen[c.Type()] = true
		if _, err := json.Marshal(c.Parameters()); err != nil {
			t.Errorf("%s parameters: %v", c.Type(), err)
		}
		comp, src, err := BuildComponent(context.Background(), c, env, json.RawMessage(`{}`), "cmp-1")
		if err != nil {
			t.Errorf("%s: %v", c.Type(), err)
			continue
		}
		if !strings.HasPrefix(comp.HTML, "<!doctype html>") || !strings.Contains(comp.HTML, `data-component-id="cmp-1"`) ||
			!strings.Contains(comp.HTML, "Content-Security-Policy") || !strings.Contains(comp.HTML, "saga:resize") {
			t.Errorf("%s: not a self-contained component document", c.Type())
		}
		if len(src) != 1 || src[0].ID != pid.String() {
			t.Errorf("%s sources = %+v", c.Type(), src)
		}
	}
}

func TestComponentsEscapeData(t *testing.T) {
	t.Parallel()
	m := newMemory()
	m.patients[0].LastName = `<script>alert(1)</script>`
	m.patients[0].Allergies = []string{`"><img src=x onerror=alert(1)>`}
	pid := m.patients[0].ID
	for _, c := range UIComponents() {
		comp, _, err := BuildComponent(context.Background(), c, UIEnv{Records: m, Now: now, PatientID: &pid}, nil, "x")
		if err != nil {
			t.Fatalf("%s: %v", c.Type(), err)
		}
		if strings.Contains(comp.HTML, "<script>alert(1)") || strings.Contains(comp.HTML, "<img src=x") {
			t.Errorf("%s does not escape patient data", c.Type())
		}
	}
}

func TestComponentNeedsAPatient(t *testing.T) {
	t.Parallel()
	_, _, err := BuildComponent(context.Background(), vitalsAnalysis{}, UIEnv{Records: newMemory(), Now: now}, json.RawMessage(`{}`), "x")
	if err == nil || !strings.Contains(err.Error(), "search_patients") {
		t.Fatalf("err = %v, want a hint to search first", err)
	}
}

func TestPatientFormPrefillsLatestVitals(t *testing.T) {
	t.Parallel()
	m := newMemory()
	pid := m.patients[0].ID
	comp, _, err := BuildComponent(context.Background(), patientForm{}, UIEnv{Records: m, Now: now, PatientID: &pid}, json.RawMessage(`{"form":"vitals"}`), "f")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-saga-form="vitals"`, `placeholder="last: 132"`, `placeholder="last: 165"`, `placeholder="last: 98"`, "data-saga-submit"} {
		if !strings.Contains(comp.HTML, want) {
			t.Errorf("form misses %s", want)
		}
	}
	if _, _, err := BuildComponent(context.Background(), patientForm{}, UIEnv{Records: m, Now: now, PatientID: &pid}, json.RawMessage(`{"form":"nope"}`), "f"); err == nil {
		t.Error("unknown form accepted")
	}
}

func TestSeriesAnalysis(t *testing.T) {
	t.Parallel()
	vs := []Vital{ // oldest first
		{Label: "Blood pressure", Value: "120/80", State: "normal"},
		{Label: "Blood pressure", Value: "130/85", State: "normal"},
		{Label: "Blood pressure", Value: "150/95", State: "watch"},
		{Label: "Blood pressure", Value: "170/100", State: "critical"},
	}
	s := buildSeries(vs)
	if len(s.Lines) != 2 || s.Min != "120" || s.Max != "170" || s.Mean != "142.5" || s.Trend != "rising" || s.Abnormal != 2 || len(s.Dots) != 2 {
		t.Fatalf("series = %+v", s)
	}
	if got := numbers("38,2 °C"); len(got) != 1 || got[0] != 38.2 {
		t.Errorf("numbers = %v", got)
	}
	if s := buildSeries([]Vital{{Label: "Pain", Value: "moderate", State: "watch"}}); s.Lines != nil || s.Latest != "moderate" {
		t.Errorf("text vital = %+v", s)
	}
}
