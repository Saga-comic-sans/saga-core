package workflow

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
)

var (
	dangers       = []string{"low", "medium", "high", "critical"}
	resourceTypes = []string{"bed", "equipment", "blood", "pharmacy", "records", "staff", "model"}
	fieldTypes    = []string{"text", "number", "select", "date"}
	nodeKinds     = []string{"trigger", "executors", "data", "resource", "targets", "danger", "approval", "notify", "response", "action"}
	responders    = []int{1, 2, 3, 5}
)

const (
	maxFields     = 30
	maxNodes      = 50
	maxValueLen   = 2000
	maxResponseMn = 7 * 24 * 60
)

// validate checks a definition the way the builder can produce it.
func validate(w Workflow) error {
	f := map[string]string{}
	if w.Title == "" {
		f["title"] = "Required"
	}
	if !slices.Contains(dangers, w.Danger) {
		f["danger"] = "Use low, medium, high or critical"
	}
	if !slices.Contains(resourceTypes, w.ResourceType) {
		f["resourceType"] = "Use bed, equipment, blood, pharmacy, records, staff or model"
	}
	if !slices.Contains(responders, w.MaxResponders) {
		f["maxResponders"] = "Use 1, 2, 3 or 5"
	}
	if w.ResponseMinutes < 1 || w.ResponseMinutes > maxResponseMn {
		f["responseMinutes"] = "Use 1 minute to 7 days"
	}
	if w.Banner && w.Danger != "critical" {
		f["banner"] = "Only critical workflows show a banner"
	}
	if len(w.Fields) > maxFields {
		f["fields"] = fmt.Sprintf("Use at most %d fields", maxFields)
	}
	seen := map[string]bool{}
	for i, fl := range w.Fields {
		key := fmt.Sprintf("fields[%d]", i)
		switch {
		case fl.ID == "":
			f[key+".id"] = "Required"
		case seen[fl.ID]:
			f[key+".id"] = "Used twice"
		}
		seen[fl.ID] = true
		if fl.Label == "" {
			f[key+".label"] = "Required"
		}
		if !slices.Contains(fieldTypes, fl.Type) {
			f[key+".type"] = "Use text, number, select or date"
		}
		if fl.Type == "select" && len(fl.Options) == 0 {
			f[key+".options"] = "A select needs options"
		}
	}
	if len(w.Nodes) > maxNodes {
		f["nodes"] = fmt.Sprintf("Use at most %d blocks", maxNodes)
	}
	for i, n := range w.Nodes {
		if n.ID == "" || !slices.Contains(nodeKinds, n.Kind) {
			f[fmt.Sprintf("nodes[%d]", i)] = "Unknown block"
		}
	}
	validateActions(f, w)
	if len(f) > 0 {
		return &domain.ValidationError{Fields: f}
	}
	return nil
}

// checkValues validates launch data against the definition's fields and
// returns the non-empty values, trimmed.
func checkValues(fields []Field, values map[string]string) (map[string]string, error) {
	f := map[string]string{}
	out := map[string]string{}
	known := map[string]bool{}
	for _, fl := range fields {
		known[fl.ID] = true
		v := strings.TrimSpace(values[fl.ID])
		key := "values." + fl.ID
		switch {
		case v == "":
			if fl.Required {
				f[key] = "Required"
			}
			continue
		case len(v) > maxValueLen:
			f[key] = fmt.Sprintf("Use at most %d characters", maxValueLen)
		case fl.Type == "number":
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				f[key] = "Use a number"
			}
		case fl.Type == "date":
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				f[key] = "Use a date (YYYY-MM-DD)"
			}
		case fl.Type == "select":
			if !slices.Contains(fl.Options, v) {
				f[key] = "Use one of the options"
			}
		}
		out[fl.ID] = v
	}
	for k := range values {
		if !known[k] {
			f["values."+k] = "Not a field of this workflow"
		}
	}
	if len(f) > 0 {
		return nil, &domain.ValidationError{Fields: f}
	}
	return out, nil
}

// summary is the run's detail line: the filled values in field order.
func summary(fields []Field, values map[string]string) string {
	parts := make([]string, 0, len(fields))
	for _, fl := range fields {
		if v := values[fl.ID]; v != "" {
			parts = append(parts, fl.Label+": "+v)
		}
	}
	return strings.Join(parts, " · ")
}
