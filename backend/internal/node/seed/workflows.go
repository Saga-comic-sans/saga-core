package seed

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
)

type starter struct {
	code, title, description, danger, resource, resourceType string
	roles                                                    []string
	fields                                                   []workflows.Field
	minutes                                                  int32
	escalate                                                 bool
	status, definedBy                                        string
	daysAgo                                                  int
}

// starters are the demo workflows of FR-WFL-013 (the web mock's list). Every
// node seeds them as its own definitions, sent to every hospital.
var starters = []starter{
	{"WF-014", "Blood transfer request", "Ask the network for blood products when local stock falls below the safety threshold.",
		"critical", "Blood bank", "blood", []string{"Head of blood bank", "On-call doctor"}, []workflows.Field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "blood", Label: "Blood type", Type: "select", Required: true, Options: []string{"O−", "O+", "A−", "A+", "B−", "B+", "AB−", "AB+"}},
			{ID: "units", Label: "Units", Type: "number", Required: true},
			{ID: "note", Label: "Clinical note", Type: "text"},
		}, 10, true, workflows.StatusActive, "Dr. Sofiane Rahmani", 3},
	{"WF-011", "ICU patient transfer", "Move a ventilated or unstable patient to a hospital with a free ICU bed.",
		"high", "Beds", "bed", []string{"Intensivist", "On-call doctor", "Head nurse"}, []workflows.Field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "support", Label: "Support needed", Type: "select", Required: true, Options: []string{"Ventilation", "Vasopressors", "Dialysis", "Monitoring only"}},
			{ID: "note", Label: "Handover summary", Type: "text", Required: true},
		}, 60, true, workflows.StatusActive, "Dr. Sofiane Rahmani", 8},
	{"WF-009", "Ventilator loan", "Borrow a ventilator from a hospital that has one idle.",
		"high", "Equipment", "equipment", []string{"Biomedical engineer"}, []workflows.Field{
			{ID: "model", Label: "Model accepted", Type: "select", Options: []string{"Any", "Hamilton C3", "Dräger Evita"}},
			{ID: "days", Label: "Loan duration (days)", Type: "number", Required: true},
		}, 60, false, workflows.StatusActive, "Karim Meziane", 29},
	{"WF-007", "Second opinion on imaging", "Share a record read-only with a specialist at another hospital and get a written opinion.",
		"medium", "Records", "records", []string{"Attending physician"}, []workflows.Field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "question", Label: "Question for the specialist", Type: "text", Required: true},
		}, 240, false, workflows.StatusActive, "Dr. Yacine Haddad", 70},
	{"WF-005", "Pharmacy stock exchange", "Swap medicines that are close to expiry for ones another hospital has in excess.",
		"low", "Pharmacy", "pharmacy", []string{"Pharmacist"}, []workflows.Field{
			{ID: "drug", Label: "Medicine", Type: "text", Required: true},
			{ID: "qty", Label: "Quantity", Type: "number", Required: true},
		}, 1440, false, workflows.StatusActive, "Amina Ferhat", 84},
	{"WF-003", "Mass casualty alert", "Warn every hospital in the network and ask for staff and beds after a major incident.",
		"critical", "Staff", "staff", []string{"Any doctor"}, []workflows.Field{
			{ID: "where", Label: "Incident location", Type: "text", Required: true},
			{ID: "victims", Label: "Estimated victims", Type: "number", Required: true},
		}, 5, true, workflows.StatusActive, "Walid Mokrani", 101},
	{"WF-016", "Maternal or newborn transfer", "Send a pregnant woman (in utero transfer) or a newborn to a higher-level maternity or neonatal unit, with the shared transfer file.",
		"critical", "Records", "records", []string{"Midwife", "Attending physician"}, []workflows.Field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "who", Label: "Transfer of", Type: "select", Required: true, Options: []string{"Mother (in utero)", "Newborn"}},
			{ID: "weeks", Label: "Gestational age (weeks)", Type: "number", Required: true},
			{ID: "reason", Label: "Reason", Type: "select", Required: true, Options: []string{"Pre-eclampsia", "Preterm labour", "Haemorrhage", "Neonatal distress", "Other"}},
			{ID: "level", Label: "Level of care needed", Type: "select", Required: true, Options: []string{"Level 2", "Level 3"}},
			{ID: "note", Label: "Handover summary", Type: "text"},
		}, 10, true, workflows.StatusDraft, "Dr. Sofiane Rahmani", 1},
	{"WF-002", "Dialysis slot request", "Book a dialysis session for a patient at a nearby hospital.",
		"medium", "Equipment", "equipment", []string{"Nephrologist"}, []workflows.Field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
		}, 240, false, workflows.StatusArchived, "Dr. Yacine Haddad", 160},
}

// SeedWorkflows adds the starter definitions as this node's own. Drafts were
// never published; the others are at published version 1.
func SeedWorkflows(ctx context.Context, q *sqlc.Queries, env *Env) error {
	nodes, err := json.Marshal(workflows.DefaultNodes())
	if err != nil {
		return err
	}
	for _, s := range starters {
		fields, err := json.Marshal(s.fields)
		if err != nil {
			return err
		}
		at := env.daysAgo(s.daysAgo, 9)
		p := sqlc.InsertWorkflowParams{
			ID: env.IDs.New(), Code: s.code, Title: s.title, Description: s.description, Danger: s.danger,
			Resource: s.resource, ResourceType: s.resourceType, NearestFirst: true, MaxResponders: 3, Roles: s.roles,
			Fields: fields, ResponseMinutes: s.minutes, Escalate: s.escalate, EscalateTo: "Network coordinator",
			NotifySms: s.danger == "critical", Banner: s.danger == "critical", Nodes: nodes, Status: s.status,
			DefinedBy: s.definedBy, CreatedAt: at,
		}
		if s.status != workflows.StatusDraft {
			p.PublishedVersion, p.PublishedAt = 1, pgtype.Timestamptz{Time: at, Valid: true}
		}
		if err := q.InsertWorkflow(ctx, p); err != nil {
			return err
		}
	}
	return nil
}
