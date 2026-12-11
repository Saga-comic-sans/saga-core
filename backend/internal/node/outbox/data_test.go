package outbox

import (
	"os"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain/workflows"
	"github.com/hikiuzrx/saga/pkg/json"
)

// dataSamples is one data payload per registered type, built from the Go types
// the sender marshals. Every type except ping must have a schema under
// backend/events/v1/<type>.schema.json that its sample matches.
var dataSamples = map[string][]any{
	TypeWorkflowPublished: {
		workflows.PublishedData{
			Code: "WF-014", Title: "Blood transfer request", Danger: "critical", ResourceType: "blood",
			Targets: nil, NearestFirst: true, MaxResponders: 3, Roles: []string{"On-call doctor"},
			Fields: []workflows.Field{
				{ID: "blood", Label: "Blood type", Type: "select", Required: true, Options: []string{"O-", "O+"}},
				{ID: "units", Label: "Units", Type: "number", Required: true},
			},
			ResponseMinutes: 10, Escalate: true, EscalateTo: "Network coordinator", Banner: true,
			Nodes: workflows.DefaultNodes(), PublishedVersion: 2, DefinedBy: "Dr. Test",
			PublishedAt: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
		},
		workflows.PublishedData{
			Code: "WF-011", Title: "ICU patient transfer", Danger: "high", ResourceType: "bed", Targets: []string{"node-b"},
			MaxResponders: 1, Roles: []string{}, Fields: []workflows.Field{}, ResponseMinutes: 60, Nodes: []workflows.Node{},
			PublishedVersion: 1, PublishedAt: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC),
		},
	},
	TypeWorkflowArchived: {workflows.ArchivedData{Code: "WF-014", PublishedVersion: 2}},
}

func TestDataSchemas(t *testing.T) {
	t.Parallel()
	for typ := range DefaultRegistry {
		if typ == TypePing {
			continue
		}
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile("../../../events/v1/" + typ + ".schema.json")
			if err != nil {
				t.Fatalf("registered type without a data schema: %v", err)
			}
			var schema map[string]any
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			samples := dataSamples[typ]
			if len(samples) == 0 {
				t.Fatal("no data sample for this type in dataSamples")
			}
			for _, s := range samples {
				b, err := json.Marshal(s)
				if err != nil {
					t.Fatal(err)
				}
				var doc any
				if err := json.Unmarshal(b, &doc); err != nil {
					t.Fatal(err)
				}
				if err := validate(schema, doc, "$"); err != nil {
					t.Fatalf("data does not match the schema: %v\n%s", err, b)
				}
			}
		})
	}
}
