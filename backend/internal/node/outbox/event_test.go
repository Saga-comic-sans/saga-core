package outbox

import (
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/platform/hlc"
	"github.com/hikiuzrx/saga/pkg/json"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func sample(to Targets) Event {
	id := uuid.New()
	return Event{
		ID: id, Origin: "node-a", To: to, Type: TypePing, Aggregate: "node", AggregateID: id,
		HLC: hlc.Pack(time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC), 3), SchemaVersion: 1,
		OccurredAt: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC), Data: json.RawMessage(`{"message":"ping"}`),
	}
}

func TestSubjectsAndMsgIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		to       Targets
		subjects []string
		suffixed bool
	}{
		{name: "one target", to: Targets{"node-b"}, subjects: []string{"saga.node-a.to.node-b.ping"}},
		{name: "broadcast", to: Targets{All}, subjects: []string{"saga.node-a.to.all.ping"}},
		{name: "several targets", to: Targets{"node-b", "node-c"}, subjects: []string{"saga.node-a.to.node-b.ping", "saga.node-a.to.node-c.ping"}, suffixed: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := sample(tc.to)
			if got := Subjects(e); !slices.Equal(got, tc.subjects) {
				t.Fatalf("subjects = %v, want %v", got, tc.subjects)
			}
			seen := map[string]bool{}
			for _, to := range e.To {
				id := MsgID(e, to)
				want := e.ID.String()
				if tc.suffixed {
					want += ":" + to
				}
				if id != want || seen[id] {
					t.Fatalf("msg id for %s = %q, want distinct %q", to, id, want)
				}
				seen[id] = true
			}
		})
	}
}

func TestTargetsJSON(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   Targets
		json string
	}{
		{Targets{All}, `"all"`},
		{Targets{"node-b", "node-c"}, `["node-b","node-c"]`},
	}
	for _, tc := range tests {
		b, err := json.Marshal(tc.in)
		if err != nil || string(b) != tc.json {
			t.Fatalf("marshal %v = %s, %v; want %s", tc.in, b, err, tc.json)
		}
		var back Targets
		if err := json.Unmarshal(b, &back); err != nil || !slices.Equal(back, tc.in) {
			t.Fatalf("round trip %s = %v, %v", b, back, err)
		}
	}
	var bad Targets
	if err := json.Unmarshal([]byte(`"node-b"`), &bad); err == nil {
		t.Fatal(`a single node id as a string must be rejected; only "all" is a string`)
	}
}

func TestRegistry(t *testing.T) {
	t.Parallel()
	if v, err := DefaultRegistry.SchemaVersion(TypePing); err != nil || v != 1 {
		t.Fatalf("ping = %d, %v", v, err)
	}
	if _, err := DefaultRegistry.SchemaVersion("patient.teleport"); !errors.Is(err, ErrUnknownType) || !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("unknown type err = %v", err)
	}
}

func TestEnvelopeMatchesSchema(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../events/v1/envelope.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	for _, to := range []Targets{{"node-b"}, {All}, {"node-b", "node-c"}} {
		b, err := json.Marshal(sample(to))
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		if err := validate(schema, doc, "$"); err != nil {
			t.Fatalf("event to %v does not match the schema: %v\n%s", to, err, b)
		}
	}

	t.Run("the validator rejects bad envelopes", func(t *testing.T) {
		t.Parallel()
		e := sample(Targets{"node-b"})
		b, _ := json.Marshal(e)
		mutations := map[string]func(m map[string]any){
			"missing field":    func(m map[string]any) { delete(m, "hlc") },
			"extra field":      func(m map[string]any) { m["home_peer_id"] = "x" },
			"bad to string":    func(m map[string]any) { m["to"] = "node-b" },
			"bad origin":       func(m map[string]any) { m["origin"] = "hospital_a" },
			"schema version 0": func(m map[string]any) { m["schema_version"] = 0 },
			"data not object":  func(m map[string]any) { m["data"] = "x" },
			"bad time":         func(m map[string]any) { m["occurred_at"] = "yesterday" },
		}
		for name, mutate := range mutations {
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			mutate(m)
			if validate(schema, m, "$") == nil {
				t.Errorf("%s: accepted", name)
			}
		}
	})
}

// validate implements the JSON Schema keywords envelope.schema.json uses; an
// unknown keyword fails, so the schema cannot outgrow this check unnoticed.
func validate(s map[string]any, v any, at string) error {
	known := map[string]bool{"$schema": true, "$id": true, "title": true, "description": true, "type": true,
		"additionalProperties": true, "required": true, "properties": true, "pattern": true, "const": true, "oneOf": true,
		"minItems": true, "uniqueItems": true, "items": true, "minLength": true, "minimum": true, "format": true}
	for k := range s {
		if !known[k] {
			return fmt.Errorf("%s: keyword %q not supported by this check", at, k)
		}
	}
	if typ, ok := s["type"].(string); ok {
		if err := checkType(typ, v); err != nil {
			return fmt.Errorf("%s: %w", at, err)
		}
	}
	if c, ok := s["const"]; ok && !reflect.DeepEqual(c, v) {
		return fmt.Errorf("%s: %v is not %v", at, v, c)
	}
	if alts, ok := s["oneOf"].([]any); ok {
		matched := 0
		for _, a := range alts {
			if validate(a.(map[string]any), v, at) == nil {
				matched++
			}
		}
		if matched != 1 {
			return fmt.Errorf("%s: matches %d of oneOf, want 1", at, matched)
		}
	}
	switch x := v.(type) {
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		for _, r := range asList(s["required"]) {
			if _, ok := x[r.(string)]; !ok {
				return fmt.Errorf("%s: missing %q", at, r)
			}
		}
		for k, val := range x {
			ps, ok := props[k].(map[string]any)
			if !ok {
				if s["additionalProperties"] == false {
					return fmt.Errorf("%s: unexpected %q", at, k)
				}
				continue
			}
			if err := validate(ps, val, at+"."+k); err != nil {
				return err
			}
		}
	case []any:
		if n, ok := s["minItems"].(float64); ok && float64(len(x)) < n {
			return fmt.Errorf("%s: %d items, want at least %v", at, len(x), n)
		}
		if s["uniqueItems"] == true {
			for i := range x {
				for j := range i {
					if reflect.DeepEqual(x[i], x[j]) {
						return fmt.Errorf("%s: duplicate item %v", at, x[i])
					}
				}
			}
		}
		if items, ok := s["items"].(map[string]any); ok {
			for i, it := range x {
				if err := validate(items, it, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	case string:
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(x) {
			return fmt.Errorf("%s: %q does not match %s", at, x, p)
		}
		if n, ok := s["minLength"].(float64); ok && float64(len(x)) < n {
			return fmt.Errorf("%s: shorter than %v", at, n)
		}
		if s["format"] == "date-time" {
			if _, err := time.Parse(time.RFC3339Nano, x); err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
		}
	case float64:
		if m, ok := s["minimum"].(float64); ok && x < m {
			return fmt.Errorf("%s: %v below minimum %v", at, x, m)
		}
	}
	return nil
}

func checkType(typ string, v any) error {
	ok := false
	switch typ {
	case "object":
		_, ok = v.(map[string]any)
	case "array":
		_, ok = v.([]any)
	case "string":
		_, ok = v.(string)
	case "integer":
		f, isNum := v.(float64)
		ok = isNum && f == math.Trunc(f)
	case "number":
		_, ok = v.(float64)
	case "boolean":
		_, ok = v.(bool)
	case "null":
		ok = v == nil
	default:
		return fmt.Errorf("type %q not supported by this check", typ)
	}
	if !ok {
		return fmt.Errorf("%v is not %s", v, typ)
	}
	return nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}
