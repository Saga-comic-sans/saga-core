package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Tool is one function the model may call. Run gets the raw JSON arguments
// and returns the JSON result the model reads; it adds the rows it used to
// the turn's sources.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any // JSON schema of the arguments
	Run         func(ctx context.Context, t *turn, args json.RawMessage) (string, error)
}

// Patient statuses the schema allows.
var statuses = []string{"admitted", "critical", "observation", "outpatient", "discharged", "transfer"}

// retrievalTools are the database tools. Each runs fixed, parameterised,
// bounded queries through Records: the model never writes SQL.
func retrievalTools() []Tool {
	return []Tool{
		{
			Name:        "search_patients",
			Description: "Find patients of this hospital by MRN (e.g. 0042-7781), national id, first name or last name. Returns up to 10 matches with their ids.",
			Parameters: object(map[string]any{
				"query": str("MRN, national id or (part of) a first or last name"),
			}, "query"),
			Run: searchPatients,
		},
		{
			Name:        "get_patient",
			Description: "Full summary of one patient: identity, stay, diagnosis, allergies, active medications and the latest value of each vital sign.",
			Parameters:  object(map[string]any{"patient_id": str("Patient id (UUID) from search_patients or list_patients")}, "patient_id"),
			Run:         getPatient,
		},
		{
			Name:        "get_vitals",
			Description: "Vital sign history of one patient, newest first. Optionally only one vital (label such as 'Heart rate', 'Blood pressure', 'SpO2', 'Temperature').",
			Parameters: object(map[string]any{
				"patient_id": str("Patient id (UUID)"),
				"label":      str("Optional: only this vital sign"),
				"limit":      map[string]any{"type": "integer", "description": "Rows to return, 1-200 (default 50)"},
			}, "patient_id"),
			Run: getVitals,
		},
		{
			Name:        "list_patients",
			Description: "List current patients in one status (e.g. every critical patient), optionally in one department. Returns up to 25, newest admissions first.",
			Parameters: object(map[string]any{
				"status":        map[string]any{"type": "string", "enum": statuses, "description": "Patient status"},
				"department_id": str("Optional department id: cardiology, emergency, icu, pediatrics, maternity, surgery, oncology"),
			}, "status"),
			Run: listPatients,
		},
		{
			Name:        "hospital_census",
			Description: "Number of current (not discharged) patients per department and status in this hospital.",
			Parameters:  object(map[string]any{}),
			Run:         census,
		},
	}
}

// ---------------------------------------------------------------- tools

func searchPatients(ctx context.Context, t *turn, raw json.RawMessage) (string, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	q := strings.TrimSpace(args.Query)
	if q == "" {
		return "", errors.New("query is required")
	}
	const limit = 10
	found, err := t.records.FindPatients(ctx, q, limit)
	if err != nil {
		return "", err
	}
	// "Karim Haddad": no row starts with both words, so search each word.
	if words := strings.Fields(q); len(found) == 0 && len(words) > 1 {
		seen := map[uuid.UUID]bool{}
		for _, w := range words {
			ps, err := t.records.FindPatients(ctx, w, limit)
			if err != nil {
				return "", err
			}
			for _, p := range ps {
				if !seen[p.ID] && len(found) < limit {
					seen[p.ID] = true
					found = append(found, p)
				}
			}
		}
	}
	out := make([]map[string]any, len(found))
	for i, p := range found {
		t.addSource(p.Source())
		out[i] = brief(p, t.req)
	}
	return result(map[string]any{"patients": out, "count": len(out)})
}

func getPatient(ctx context.Context, t *turn, raw json.RawMessage) (string, error) {
	p, err := patientArg(ctx, t, raw)
	if err != nil {
		return "", err
	}
	meds, err := t.records.PatientMedications(ctx, p.ID)
	if err != nil {
		return "", err
	}
	vitals, err := t.records.PatientVitals(ctx, p.ID, 100)
	if err != nil {
		return "", err
	}
	latest := map[string]bool{}
	var vs []map[string]any
	for _, v := range vitals { // newest first: keep the first of each label
		if !latest[v.Label] {
			latest[v.Label] = true
			vs = append(vs, vital(v))
		}
	}
	ms := make([]map[string]any, len(meds))
	for i, m := range meds {
		ms[i] = map[string]any{"name": m.Name, "dose": m.Dose, "frequency": m.Frequency, "prescribed_by": m.PrescribedBy, "since": m.Since.Format("2006-01-02")}
	}
	out := brief(p, t.req)
	out["blood_type"] = p.BloodType
	out["allergies"] = p.Allergies
	out["reason"] = p.Reason
	out["diagnosis_code"] = p.DiagnosisCode
	out["admitted_at"] = p.AdmittedAt.Format("2006-01-02 15:04")
	out["medications"] = ms
	out["latest_vitals"] = vs
	return result(out)
}

func getVitals(ctx context.Context, t *turn, raw json.RawMessage) (string, error) {
	var args struct {
		Label string `json:"label"`
		Limit int    `json:"limit"`
	}
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	p, err := patientArg(ctx, t, raw)
	if err != nil {
		return "", err
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	vitals, err := t.records.PatientVitals(ctx, p.ID, 200)
	if err != nil {
		return "", err
	}
	var out []map[string]any
	for _, v := range vitals {
		if args.Label != "" && !strings.EqualFold(v.Label, args.Label) {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, vital(v))
	}
	return result(map[string]any{"patient": p.Name(), "vitals": out, "count": len(out)})
}

func listPatients(ctx context.Context, t *turn, raw json.RawMessage) (string, error) {
	var args struct {
		Status       string `json:"status"`
		DepartmentID string `json:"department_id"`
	}
	if err := decode(raw, &args); err != nil {
		return "", err
	}
	ok := false
	for _, s := range statuses {
		ok = ok || s == args.Status
	}
	if !ok {
		return "", fmt.Errorf("status must be one of %s", strings.Join(statuses, ", "))
	}
	var dept *string
	if d := strings.TrimSpace(args.DepartmentID); d != "" {
		dept = &d
	}
	ps, err := t.records.PatientsInStatus(ctx, args.Status, dept, 25)
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, len(ps))
	for i, p := range ps {
		t.addSource(p.Source())
		out[i] = brief(p, t.req)
	}
	return result(map[string]any{"patients": out, "count": len(out)})
}

func census(ctx context.Context, t *turn, _ json.RawMessage) (string, error) {
	rows, err := t.records.Census(ctx)
	if err != nil {
		return "", err
	}
	byDept := map[string]map[string]int{}
	var order []string
	total := 0
	for _, r := range rows {
		if byDept[r.Department] == nil {
			byDept[r.Department] = map[string]int{}
			order = append(order, r.Department)
		}
		byDept[r.Department][r.Status] = r.Patients
		total += r.Patients
	}
	out := make([]map[string]any, len(order))
	for i, d := range order {
		out[i] = map[string]any{"department": d, "by_status": byDept[d]}
	}
	return result(map[string]any{"departments": out, "total_current_patients": total})
}

// ---------------------------------------------------------------- helpers

// patientArg reads patient_id from raw and loads the patient (a source of the answer).
func patientArg(ctx context.Context, t *turn, raw json.RawMessage) (Patient, error) {
	var args struct {
		PatientID string `json:"patient_id"`
	}
	if err := decode(raw, &args); err != nil {
		return Patient{}, err
	}
	id, err := uuid.Parse(strings.TrimSpace(args.PatientID))
	if err != nil {
		return Patient{}, errors.New("patient_id is not a valid patient id; find it with search_patients first")
	}
	p, err := t.records.PatientSummary(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return Patient{}, errors.New("no patient with this id on this node")
	}
	if err != nil {
		return Patient{}, err
	}
	t.addSource(p.Source())
	return p, nil
}

func brief(p Patient, req Request) map[string]any {
	return map[string]any{
		"id": p.ID.String(), "name": p.Name(), "mrn": p.MRN, "sex": p.Sex, "age": p.Age(req.Now),
		"department": p.Department, "ward": p.Ward, "bed": p.Bed, "status": p.Status, "diagnosis": p.Diagnosis,
	}
}

func vital(v Vital) map[string]any {
	return map[string]any{"label": v.Label, "value": v.Value, "unit": v.Unit, "range": v.Range, "state": v.State, "taken_at": v.TakenAt.Format("2006-01-02 15:04")}
}

func decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("arguments are not valid JSON: %w", err)
	}
	return nil
}

func result(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func object(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
