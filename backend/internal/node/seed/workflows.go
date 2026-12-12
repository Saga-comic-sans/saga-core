package seed

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/workflow"
)

type field = workflow.Field

type starter struct {
	code, title, danger, resource, resourceType, description, status, definedBy string
	roles                                                                       []string
	minutes, days                                                               int
	escalate                                                                    bool
	fields                                                                      []field
}

var bloodTypes = []string{"O−", "O+", "A−", "A+", "B−", "B+", "AB−", "AB+"}

// starters are the demo's starter workflows (FR-WFL-013), defined by every
// hospital for itself. Targets are every peer.
var starters = []starter{
	{"WF-014", "Blood transfer request", "critical", "Blood bank", "blood",
		"Ask the network for blood products when local stock falls below the safety threshold.", "active", "Dr. Sofiane Rahmani",
		[]string{"Head of blood bank", "On-call doctor"}, 10, 3, true, []field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "blood", Label: "Blood type", Type: "select", Required: true, Options: bloodTypes},
			{ID: "units", Label: "Units", Type: "number", Required: true},
			{ID: "note", Label: "Clinical note", Type: "text"},
		}},
	{"WF-011", "ICU patient transfer", "high", "Beds", "bed",
		"Move a ventilated or unstable patient to a hospital with a free ICU bed.", "active", "Dr. Sofiane Rahmani",
		[]string{"Intensivist", "On-call doctor", "Head nurse"}, 60, 8, true, []field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "support", Label: "Support needed", Type: "select", Required: true, Options: []string{"Ventilation", "Vasopressors", "Dialysis", "Monitoring only"}},
			{ID: "note", Label: "Handover summary", Type: "text", Required: true},
		}},
	{"WF-009", "Ventilator loan", "high", "Equipment", "equipment",
		"Borrow a ventilator from a hospital that has one idle.", "active", "Karim Meziane",
		[]string{"Biomedical engineer"}, 60, 29, false, []field{
			{ID: "model", Label: "Model accepted", Type: "select", Options: []string{"Any", "Hamilton C3", "Dräger Evita"}},
			{ID: "days", Label: "Loan duration (days)", Type: "number", Required: true},
		}},
	{"WF-007", "Second opinion on imaging", "medium", "Records", "records",
		"Share a record read-only with a specialist at another hospital and get a written opinion.", "active", "Dr. Yacine Haddad",
		[]string{"Attending physician"}, 240, 70, false, []field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "question", Label: "Question for the specialist", Type: "text", Required: true},
		}},
	{"WF-005", "Pharmacy stock exchange", "low", "Pharmacy", "pharmacy",
		"Swap medicines that are close to expiry for ones another hospital has in excess.", "active", "Amina Ferhat",
		[]string{"Pharmacist"}, 1440, 84, false, []field{
			{ID: "drug", Label: "Medicine", Type: "text", Required: true},
			{ID: "qty", Label: "Quantity", Type: "number", Required: true},
		}},
	{"WF-003", "Mass casualty alert", "critical", "Staff", "staff",
		"Warn every hospital in the network and ask for staff and beds after a major incident.", "active", "Walid Mokrani",
		[]string{"Any doctor"}, 5, 101, true, []field{
			{ID: "where", Label: "Incident location", Type: "text", Required: true},
			{ID: "victims", Label: "Estimated victims", Type: "number", Required: true},
		}},
	{"WF-016", "Maternal or newborn transfer", "critical", "Records", "records",
		"Send a pregnant woman (in utero transfer) or a newborn to a higher-level maternity or neonatal unit, with the shared transfer file.",
		"draft", "Dr. Sofiane Rahmani", []string{"Midwife", "Attending physician"}, 10, 1, true, []field{
			{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true},
			{ID: "who", Label: "Transfer of", Type: "select", Required: true, Options: []string{"Mother (in utero)", "Newborn"}},
			{ID: "weeks", Label: "Gestational age (weeks)", Type: "number", Required: true},
			{ID: "reason", Label: "Reason", Type: "select", Required: true, Options: []string{"Pre-eclampsia", "Preterm labour", "Haemorrhage", "Neonatal distress", "Other"}},
			{ID: "level", Label: "Level of care needed", Type: "select", Required: true, Options: []string{"Level 2", "Level 3"}},
			{ID: "note", Label: "Handover summary", Type: "text"},
		}},
	{"WF-020", "Federated training: critical risk", "low", "critical_risk", "model",
		"Train the critical-risk model with other hospitals without sharing patient data: each hospital trains on its own " +
			"rows and sends only model parameters. Accept only if your hospital can spare a few minutes of CPU.",
		"active", "Dr. Yacine Haddad", []string{"Attending physician", "Head of department"}, 5, 2, false, []field{
			{ID: "model_kind", Label: "Model", Type: "select", Required: true, Options: []string{"mlp", "random_forest"}},
			{ID: "rounds", Label: "Rounds (neural network only)", Type: "number"},
		}},
	{"WF-002", "Dialysis slot request", "medium", "Equipment", "equipment",
		"Book a dialysis session for a patient at a nearby hospital.", "archived", "Dr. Yacine Haddad",
		[]string{"Nephrologist"}, 240, 160, false, []field{{ID: "mrn", Label: "Patient MRN", Type: "text", Required: true}}},
}

func SeedWorkflows(ctx context.Context, q *sqlc.Queries, env *Env) error {
	nodes, err := json.Marshal(workflow.DefaultNodes())
	if err != nil {
		return err
	}
	for _, s := range starters {
		fields, err := json.Marshal(s.fields)
		if err != nil {
			return err
		}
		at := env.daysAgo(s.days, 10)
		published, version := pgtype.Timestamptz{Time: at, Valid: true}, int32(3)
		if s.status == workflow.StatusDraft {
			published, version = pgtype.Timestamptz{}, 0
		}
		if err := q.InsertWorkflow(ctx, sqlc.InsertWorkflowParams{
			ID: env.id("wf-" + s.code), Code: s.code, Title: s.title, Description: s.description, Danger: s.danger,
			Resource: s.resource, ResourceType: s.resourceType, NearestFirst: true, MaxResponders: 3, Roles: s.roles,
			Fields: fields, ResponseMinutes: int32(s.minutes), Escalate: s.escalate, EscalateTo: "Network coordinator",
			NotifySms: true, Banner: s.danger == "critical", Nodes: nodes, Status: s.status, PublishedVersion: version,
			DefinedBy: s.definedBy, PublishedAt: published, UpdatedAt: at, Scope: workflow.ScopeExternal, Actions: []byte("[]"),
		}); err != nil {
			return fmt.Errorf("workflow %s: %w", s.code, err)
		}
	}
	return nil
}
