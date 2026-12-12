package federated

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Event payloads (backend/events/v1/fl.*.schema.json). Hospitals are named by
// node id: peer ids are local to each node.

type wireCapability struct {
	Task      string `json:"task"`
	ModelKind string `json:"modelKind"`
	NSamples  int    `json:"nSamples"`
}

type capabilitiesPublished struct {
	TrainerVersion string           `json:"trainerVersion"`
	Capabilities   []wireCapability `json:"capabilities"`
	PublishedAt    time.Time        `json:"publishedAt"`
}

type sessionStarted struct {
	RunID           uuid.UUID      `json:"runId"`
	Task            string         `json:"task"`
	ModelKind       string         `json:"modelKind"`
	Protocol        string         `json:"protocol"`
	Hyperparams     map[string]any `json:"hyperparams"`
	Rounds          int            `json:"rounds"`
	MinParticipants int            `json:"minParticipants"`
	RoundTimeoutS   int            `json:"roundTimeoutS"`
	TrainerVersion  string         `json:"trainerVersion"`
	Participants    []string       `json:"participants"`
}

type roundStarted struct {
	RunID       uuid.UUID       `json:"runId"`
	Round       int             `json:"round"`
	GlobalModel json.RawMessage `json:"globalModel"`
	Deadline    time.Time       `json:"deadline"`
}

type updateSubmitted struct {
	RunID    uuid.UUID       `json:"runId"`
	Round    int             `json:"round"`
	Model    json.RawMessage `json:"model"`
	NSamples int             `json:"nSamples"`
	Metrics  map[string]any  `json:"metrics"`
}

type sessionCompleted struct {
	RunID      uuid.UUID       `json:"runId"`
	FinalModel json.RawMessage `json:"finalModel"`
	RoundsDone int             `json:"roundsDone"`
	Metrics    map[string]any  `json:"metrics"`
}

type sessionFailed struct {
	RunID  uuid.UUID `json:"runId"`
	Reason string    `json:"reason"`
}

var blobFormats = []string{"saga.mlp/v1", "saga.forest/v1"}

// checkBlob is the node-side check of a model blob: size, JSON object, known
// format and task. The trainer validates shapes and values when it loads one.
func checkBlob(raw []byte, task string) error {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return errors.New("model missing")
	}
	if len(raw) > MaxBlobBytes {
		return fmt.Errorf("model is %d bytes, over %d", len(raw), MaxBlobBytes)
	}
	var head struct {
		Format string `json:"format"`
		Task   string `json:"task"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return fmt.Errorf("model: %w", err)
	}
	if !slices.Contains(blobFormats, head.Format) {
		return fmt.Errorf("model format %q", head.Format)
	}
	if head.Task != task {
		return fmt.Errorf("model task %q, want %q", head.Task, task)
	}
	return nil
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func (s *Service) emit(ctx context.Context, tx domain.Tx, typ string, id uuid.UUID, to []string, data any) error {
	if len(to) == 0 {
		return nil
	}
	_, err := s.d.Events.Emit(ctx, tx, domain.PeerEvent{Type: typ, Aggregate: "fl_session", AggregateID: id, To: to, Data: data})
	return err
}

// others returns the node ids of a session's participants other than this node.
func others(ps []Participant) []string {
	var out []string
	for _, p := range ps {
		if !p.Self {
			out = append(out, p.Node)
		}
	}
	return out
}

// Apply stores an event another hospital sent, inside the inbox transaction.
// origin is the sender's node id.
func (s *Service) Apply(ctx context.Context, tx domain.Tx, origin, typ string, data []byte) error {
	from, err := s.d.Repo.PeerByNode(ctx, tx, origin)
	if err != nil {
		return fmt.Errorf("%s from %s: %w", typ, origin, err)
	}
	switch typ {
	case EventCapabilities:
		var e capabilitiesPublished
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyCapabilities(ctx, tx, from, e)
	case EventStarted:
		var e sessionStarted
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyStarted(ctx, tx, from, e)
	case EventRound:
		var e roundStarted
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyRound(ctx, tx, from, e)
	case EventUpdate:
		var e updateSubmitted
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyUpdate(ctx, tx, from, e)
	case EventCompleted:
		var e sessionCompleted
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyCompleted(ctx, tx, from, e)
	case EventFailed:
		var e sessionFailed
		if err := json.Unmarshal(data, &e); err != nil {
			return fmt.Errorf("%s: %w", typ, err)
		}
		return s.applyFailed(ctx, tx, from, e)
	}
	return fmt.Errorf("federated: no handler for %q", typ)
}

func (s *Service) applyCapabilities(ctx context.Context, tx domain.Tx, from Peer, e capabilitiesPublished) error {
	caps := make([]Capability, 0, len(e.Capabilities))
	for _, c := range e.Capabilities {
		if !slices.Contains(ModelKinds, c.ModelKind) || c.Task == "" || c.NSamples < 0 {
			continue // a kind this node does not know: ignore it, keep the others
		}
		caps = append(caps, Capability{
			PeerID: from.ID, Task: c.Task, ModelKind: c.ModelKind, TrainerVersion: e.TrainerVersion,
			NSamples: c.NSamples, PublishedAt: e.PublishedAt,
		})
	}
	return s.d.Repo.ReplaceCapabilities(ctx, tx, from.ID, caps, e.PublishedAt)
}

// receivedSession loads a session the sender coordinates; ErrNotFound when
// this node has none, ErrForbidden when someone else coordinates it.
func (s *Service) receivedSession(ctx context.Context, tx domain.Tx, from Peer, id uuid.UUID) (Session, error) {
	sess, err := s.d.Repo.SessionForUpdate(ctx, tx, id)
	if err != nil {
		return Session{}, err
	}
	if sess.Own() || *sess.OriginPeerID != from.ID {
		return Session{}, fmt.Errorf("session %s is not coordinated by %s: %w", id, from.NodeID, domain.ErrForbidden)
	}
	return sess, nil
}

func (s *Service) applyStarted(ctx context.Context, tx domain.Tx, from Peer, e sessionStarted) error {
	if _, err := s.d.Repo.Session(ctx, tx, e.RunID); err == nil {
		return nil // already stored
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	ok, err := s.d.Repo.RunExists(ctx, tx, e.RunID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s: run %s not received yet", EventStarted, e.RunID) // retried after run.created
	}
	if !slices.Contains(ModelKinds, e.ModelKind) || e.Rounds < 1 {
		return fmt.Errorf("%s: model kind %q, %d rounds: %w", EventStarted, e.ModelKind, e.Rounds, domain.ErrValidation)
	}
	origin := from.ID
	sess := Session{
		ID: e.RunID, OriginPeerID: &origin, Task: e.Task, ModelKind: e.ModelKind, Protocol: e.Protocol,
		Hyperparams: e.Hyperparams, Rounds: e.Rounds, CurrentRound: 0, MinParticipants: e.MinParticipants,
		RoundTimeoutS: e.RoundTimeoutS, TrainerVersion: e.TrainerVersion, Status: StatusTraining,
	}
	if err := s.d.Repo.InsertSession(ctx, tx, sess); err != nil {
		return err
	}
	for _, node := range e.Participants {
		p, err := s.d.Repo.PeerByNode(ctx, tx, node)
		if errors.Is(err, domain.ErrNotFound) {
			continue // a hospital this node does not know
		}
		if err != nil {
			return err
		}
		if err := s.d.Repo.UpsertParticipant(ctx, tx, Participant{SessionID: e.RunID, PeerID: p.ID}); err != nil {
			return err
		}
	}
	msg := fmt.Sprintf("Federated training started by %s: %s, %d round%s, %d hospitals",
		from.Name, e.ModelKind, e.Rounds, plural(e.Rounds), len(e.Participants))
	if err := s.log(ctx, tx, e.RunID, "fl_started", from.Name, msg); err != nil {
		return err
	}
	return s.publish(ctx, tx, e.RunID)
}

func (s *Service) applyRound(ctx context.Context, tx domain.Tx, from Peer, e roundStarted) error {
	sess, err := s.receivedSession(ctx, tx, from, e.RunID)
	if err != nil {
		return err
	}
	if sess.Status != StatusTraining || e.Round <= sess.CurrentRound {
		return nil // stale or repeated
	}
	if !isNull(e.GlobalModel) {
		if err := checkBlob(e.GlobalModel, sess.Task); err != nil {
			return fmt.Errorf("%s: %w: %w", EventRound, err, domain.ErrValidation)
		}
		origin := from.ID
		if err := s.d.Repo.InsertModel(ctx, tx, Model{
			ID: s.d.IDs.New(), SessionID: sess.ID, OriginPeerID: &origin, Round: e.Round - 1, Blob: e.GlobalModel,
			CreatedAt: s.d.Clock.Now(),
		}); err != nil {
			return err
		}
	}
	sess.CurrentRound = e.Round
	deadline := e.Deadline
	sess.RoundDeadline = &deadline
	if err := s.d.Repo.UpdateSession(ctx, tx, sess); err != nil {
		return err
	}
	if err := s.log(ctx, tx, sess.ID, "fl_round", from.Name, fmt.Sprintf("Round %d of %d started", e.Round, sess.Rounds)); err != nil {
		return err
	}
	return s.publish(ctx, tx, sess.ID)
}

func (s *Service) applyUpdate(ctx context.Context, tx domain.Tx, from Peer, e updateSubmitted) error {
	sess, err := s.d.Repo.SessionForUpdate(ctx, tx, e.RunID)
	if err != nil {
		return err
	}
	if !sess.Own() {
		return fmt.Errorf("%s: session %s is not coordinated here: %w", EventUpdate, e.RunID, domain.ErrForbidden)
	}
	parts, err := s.d.Repo.Participants(ctx, tx, sess.ID)
	if err != nil {
		return err
	}
	idx := slices.IndexFunc(parts, func(p Participant) bool { return p.PeerID == from.ID })
	if idx < 0 {
		return fmt.Errorf("%s: %s is not a participant of %s: %w", EventUpdate, from.NodeID, sess.ID, domain.ErrForbidden)
	}
	if sess.Status != StatusTraining || e.Round != sess.CurrentRound {
		return s.log(ctx, tx, sess.ID, "fl_late", from.Name,
			fmt.Sprintf("Ignored an update for round %d from %s: the session is at round %d (%s)", e.Round, from.Name, sess.CurrentRound, sess.Status))
	}
	if err := checkBlob(e.Model, sess.Task); err != nil {
		return fmt.Errorf("%s: %w: %w", EventUpdate, err, domain.ErrValidation)
	}
	if e.NSamples < 1 {
		return fmt.Errorf("%s: n_samples %d: %w", EventUpdate, e.NSamples, domain.ErrValidation)
	}
	inserted, err := s.d.Repo.InsertUpdate(ctx, tx, Update{
		SessionID: sess.ID, Round: e.Round, PeerID: from.ID, Blob: e.Model, NSamples: e.NSamples, Metrics: e.Metrics,
		ReceivedAt: s.d.Clock.Now(),
	})
	if err != nil || !inserted {
		return err
	}
	p := parts[idx]
	n := e.NSamples
	p.NSamples, p.LastRound = &n, e.Round
	if err := s.d.Repo.UpsertParticipant(ctx, tx, p); err != nil {
		return err
	}
	msg := fmt.Sprintf("Round %d: update received from %s (%d samples%s)", e.Round, from.Name, e.NSamples, aucText(e.Metrics))
	if err := s.log(ctx, tx, sess.ID, "fl_update", from.Name, msg); err != nil {
		return err
	}
	return s.publish(ctx, tx, sess.ID)
}

func (s *Service) applyCompleted(ctx context.Context, tx domain.Tx, from Peer, e sessionCompleted) error {
	sess, err := s.receivedSession(ctx, tx, from, e.RunID)
	if err != nil {
		return err
	}
	if sess.Status == StatusCompleted {
		return nil
	}
	if err := checkBlob(e.FinalModel, sess.Task); err != nil {
		return fmt.Errorf("%s: %w: %w", EventCompleted, err, domain.ErrValidation)
	}
	origin := from.ID
	if err := s.d.Repo.InsertModel(ctx, tx, Model{
		ID: s.d.IDs.New(), SessionID: sess.ID, OriginPeerID: &origin, Round: e.RoundsDone, Blob: e.FinalModel,
		Metrics: e.Metrics, IsFinal: true, CreatedAt: s.d.Clock.Now(),
	}); err != nil {
		return err
	}
	sess.Status, sess.CurrentRound, sess.RoundDeadline = StatusCompleted, e.RoundsDone, nil
	if err := s.d.Repo.UpdateSession(ctx, tx, sess); err != nil {
		return err
	}
	if err := s.log(ctx, tx, sess.ID, "fl_completed", from.Name, "Federated training completed; final model received"); err != nil {
		return err
	}
	if err := s.d.Audit.Record(ctx, tx, system(s.d.Clock.Now(), "received federated model", sess.Title, sess.ID)); err != nil {
		return err
	}
	return s.publish(ctx, tx, sess.ID)
}

func (s *Service) applyFailed(ctx context.Context, tx domain.Tx, from Peer, e sessionFailed) error {
	sess, err := s.receivedSession(ctx, tx, from, e.RunID)
	if err != nil {
		return err
	}
	if sess.Status != StatusTraining {
		return nil
	}
	sess.Status, sess.FailureReason, sess.RoundDeadline = StatusFailed, e.Reason, nil
	if err := s.d.Repo.UpdateSession(ctx, tx, sess); err != nil {
		return err
	}
	if err := s.log(ctx, tx, sess.ID, "fl_failed", from.Name, "Federated training stopped: "+reasonText(e.Reason)); err != nil {
		return err
	}
	return s.publish(ctx, tx, sess.ID)
}

// fail ends a session this node coordinates and tells the participants.
func (s *Service) fail(ctx context.Context, tx domain.Tx, sess *Session, reason, line string, now time.Time) error {
	sess.Status, sess.FailureReason, sess.RoundDeadline = StatusFailed, reason, nil
	if err := s.d.Repo.UpdateSession(ctx, tx, *sess); err != nil {
		return err
	}
	sess.Version++
	parts, err := s.d.Repo.Participants(ctx, tx, sess.ID)
	if err != nil {
		return err
	}
	if err := s.emit(ctx, tx, EventFailed, sess.ID, others(parts), sessionFailed{RunID: sess.ID, Reason: reason}); err != nil {
		return err
	}
	if err := s.log(ctx, tx, sess.ID, "fl_failed", "", line); err != nil {
		return err
	}
	if err := s.d.Audit.Record(ctx, tx, system(now, "federated training failed", sess.Title+": "+reason, sess.ID)); err != nil {
		return err
	}
	return s.publish(ctx, tx, sess.ID)
}

func reasonText(r string) string {
	switch r {
	case FailNotEnoughParticipants:
		return "not enough hospitals accepted"
	case FailNotEnoughUpdates:
		return "not enough hospitals sent their update in time"
	case FailCancelled:
		return "cancelled by the coordinating hospital"
	case FailTrainer:
		return "the trainer failed at the coordinating hospital"
	}
	return r
}

func aucText(m map[string]any) string {
	if v, ok := m["holdout_auc"].(float64); ok {
		return ", holdout AUC " + strconv.FormatFloat(v, 'f', 3, 64)
	}
	return ""
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
