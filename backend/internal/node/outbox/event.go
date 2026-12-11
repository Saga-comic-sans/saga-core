package outbox

import (
	"errors"
	"fmt"
	"time"

	"github.com/hikiuzrx/saga/pkg/json"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// All is the target of a broadcast to every peer.
const All = "all"

// TypePing is a test event that carries no business data.
const TypePing = "ping"

// Workflow definition types; their data schemas are in backend/events/v1/.
const (
	TypeWorkflowPublished = "workflow.published"
	TypeWorkflowArchived  = "workflow.archived"
	TypeRunCreated        = "run.created"
	TypeRunAnswered       = "run.answered"
	TypeRunFulfilled      = "run.fulfilled"
)

// ErrInvalidEvent wraps every reason Emit refuses an event.
var ErrInvalidEvent = errors.New("outbox: invalid event")

var (
	ErrUnknownType = fmt.Errorf("%w: unknown type", ErrInvalidEvent)
	// ErrBadTargets wraps every problem with Event.To.
	ErrBadTargets    = fmt.Errorf("%w: bad targets", ErrInvalidEvent)
	ErrNoTargets     = fmt.Errorf("%w: none", ErrBadTargets)
	ErrUnknownTarget = fmt.Errorf("%w: unknown node", ErrBadTargets)
	ErrSelfTarget    = fmt.Errorf("%w: a node does not send to itself", ErrBadTargets)
)

// Event is the envelope every node publishes (backend/events/v1/envelope.schema.json).
type Event struct {
	ID            uuid.UUID       `json:"event_id"`
	Origin        string          `json:"origin"`
	To            Targets         `json:"to"`
	Type          string          `json:"type"`
	Aggregate     string          `json:"aggregate"`
	AggregateID   uuid.UUID       `json:"aggregate_id"`
	HLC           int64           `json:"hlc"`
	SchemaVersion int             `json:"schema_version"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Data          json.RawMessage `json:"data"`
}

// Targets lists receiving node ids; Targets{All} is a broadcast, encoded as the string "all".
type Targets []string

// Broadcast reports whether t addresses every peer.
func (t Targets) Broadcast() bool { return len(t) == 1 && t[0] == All }

func (t Targets) MarshalJSON() ([]byte, error) {
	if t.Broadcast() {
		return json.Marshal(All)
	}
	return json.Marshal([]string(t))
}

func (t *Targets) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		if s != All {
			return fmt.Errorf("outbox: to must be %q or a list of node ids, got %q", All, s)
		}
		*t = Targets{All}
		return nil
	}
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*t = list
	return nil
}

// Subjects is one NATS subject per target: saga.<origin>.to.<target>.<type>.
func Subjects(e Event) []string {
	out := make([]string, len(e.To))
	for i, to := range e.To {
		out[i] = "saga." + e.Origin + ".to." + to + "." + e.Type
	}
	return out
}

// MsgID is the deduplication id of the message sent to target: the event id,
// suffixed with the target when the event has several.
func MsgID(e Event, target string) string {
	if len(e.To) <= 1 {
		return e.ID.String()
	}
	return e.ID.String() + ":" + target
}

// Registry maps each allowed event type to its current schema version.
type Registry map[string]int

// DefaultRegistry is the set of event types this node may emit.
var DefaultRegistry = Registry{
	TypePing: 1, TypeWorkflowPublished: 1, TypeWorkflowArchived: 1,
	TypeRunCreated: 1, TypeRunAnswered: 1, TypeRunFulfilled: 1,
}

// SchemaVersion returns the version of a registered type.
func (r Registry) SchemaVersion(typ string) (int, error) {
	v, ok := r[typ]
	if !ok {
		return 0, fmt.Errorf("%w %q", ErrUnknownType, typ)
	}
	return v, nil
}
