// Package federated trains shared prediction models across hospitals without
// moving patient data (docs/federated-learning.md). A training is a workflow
// run whose workflow has resource type "model"; the hospital that launched it
// coordinates the session, the hospitals that accepted train on their own data
// and send only model parameters. The model logic lives in the Python trainer,
// reached through Trainer; this package treats models as opaque JSON blobs.
package federated

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Tasks, model kinds and protocols.
const (
	TaskCriticalRisk  = "critical_risk"
	KindMLP           = "mlp"
	KindForest        = "random_forest"
	ProtocolFedAvg    = "fedavg"
	ProtocolMerge     = "ensemble_merge"
	ResourceTypeModel = "model" // workflows.resource_type of a training workflow
)

// Session statuses.
const (
	StatusTraining  = "training"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

// Failure reasons.
const (
	FailNotEnoughParticipants = "not_enough_participants"
	FailNotEnoughUpdates      = "not_enough_updates"
	FailCancelled             = "cancelled"
	FailTrainer               = "trainer_error"
)

// Event types sent between hospitals (backend/events/v1/fl.*.schema.json).
const (
	EventCapabilities = "fl.capabilities.published"
	EventStarted      = "fl.session.started"
	EventRound        = "fl.round.started"
	EventUpdate       = "fl.update.submitted"
	EventCompleted    = "fl.session.completed"
	EventFailed       = "fl.session.failed"
)

// EventTypes lists the inbound types Apply handles.
var EventTypes = []string{EventCapabilities, EventStarted, EventRound, EventUpdate, EventCompleted, EventFailed}

// Tasks this node knows; the trainer must support them too.
var Tasks = []string{TaskCriticalRisk}

// ModelKinds this node knows.
var ModelKinds = []string{KindMLP, KindForest}

// Peer is a hospital as this node knows it.
type Peer struct {
	ID     uuid.UUID
	NodeID string
	Name   string
	IsSelf bool
}

// Capability says a hospital can train a model kind for a task.
type Capability struct {
	PeerID         uuid.UUID
	Node           string
	Hospital       string
	Self           bool
	Task           string
	ModelKind      string
	TrainerVersion string
	NSamples       int
	PublishedAt    time.Time
}

// Session is one training. Its id is the workflow run's id. OriginPeerID is nil
// when this node coordinates it.
type Session struct {
	ID              uuid.UUID
	OriginPeerID    *uuid.UUID
	Task            string
	ModelKind       string
	Protocol        string
	Hyperparams     map[string]any
	Rounds          int
	CurrentRound    int
	MinParticipants int
	RoundTimeoutS   int
	RoundDeadline   *time.Time
	Retried         bool
	TrainerVersion  string
	Status          string
	FailureReason   string
	LocalRound      int
	LocalDone       bool
	Comparison      Comparison
	Version         int64
	CreatedAt       time.Time
	UpdatedAt       time.Time

	// From the run and the coordinator's peer row.
	Title           string
	Coordinator     string
	CoordinatorNode string
}

// Own reports whether this node coordinates the session.
func (s Session) Own() bool { return s.OriginPeerID == nil }

// Comparison is this node's result: a model trained on its data alone vs the
// federated model, on its holdout rows and on the shared network test set.
type Comparison struct {
	AloneHoldoutAUC     *float64 `json:"aloneHoldoutAuc,omitempty"`
	AloneTestAUC        *float64 `json:"aloneTestAuc,omitempty"`
	FederatedHoldoutAUC *float64 `json:"federatedHoldoutAuc,omitempty"`
	FederatedTestAUC    *float64 `json:"federatedTestAuc,omitempty"`
	Predicted           int      `json:"predicted"`
	Error               string   `json:"error,omitempty"`
}

// Participant is a hospital taking part in a session.
type Participant struct {
	SessionID uuid.UUID
	PeerID    uuid.UUID
	Node      string
	Name      string
	Self      bool
	NSamples  *int
	LastRound int
}

// Model is a global model version: the result of one round, or the final model.
type Model struct {
	ID           uuid.UUID
	SessionID    uuid.UUID
	OriginPeerID *uuid.UUID
	Round        int
	Blob         json.RawMessage
	Metrics      map[string]any
	IsFinal      bool
	CreatedAt    time.Time
}

// Update is one hospital's trained model for a round, held by the coordinator.
type Update struct {
	SessionID  uuid.UUID
	Round      int
	PeerID     uuid.UUID
	Node       string
	Blob       json.RawMessage
	NSamples   int
	Metrics    map[string]any
	ReceivedAt time.Time
}

// JobRecord is one trainer run on this node.
type JobRecord struct {
	ID         uuid.UUID
	SessionID  *uuid.UUID
	Command    string
	Status     string // running, ok, failed, timeout
	ExitCode   *int
	LogTail    string
	Error      string
	StartedAt  time.Time
	FinishedAt *time.Time
}

// Sample is one synthetic training row of this hospital.
type Sample struct {
	Age         float64
	Sex         string
	Department  string
	HeartRate   float64
	SystolicBP  float64
	SpO2        float64
	Temperature float64
	RespRate    float64
	Label       bool
}

// PatientFeatures is the raw input of a prediction for one of this hospital's
// own patients; a nil vital is missing and imputed by the trainer.
type PatientFeatures struct {
	PatientID   uuid.UUID
	Age         float64
	Sex         string
	Department  string
	HeartRate   *float64
	SystolicBP  *float64
	SpO2        *float64
	Temperature *float64
}

// Prediction is a patient's score from a final federated model.
type Prediction struct {
	PatientID  uuid.UUID
	Task       string
	ModelID    uuid.UUID
	SessionID  uuid.UUID
	Score      float64
	ComputedAt time.Time
	ModelKind  string
	Round      int
	Title      string
}

// PendingRun is an outgoing training run that has no session yet.
type PendingRun struct {
	RunID         uuid.UUID
	Title         string
	Task          string // the workflow's resource
	Values        map[string]string
	Status        string
	DueAt         time.Time
	Asked         int
	Answered      int
	MaxResponders int
	Accepted      []Peer
}

// LogEntry is a line of a run's log (shared with the workflow run log).
type LogEntry struct {
	ID       uuid.UUID
	RunID    uuid.UUID
	At       time.Time
	Kind     string
	Hospital string
	Message  string
}

// Repo is the storage the package needs.
type Repo interface {
	Self(ctx context.Context, tx domain.Tx) (Peer, error)
	PeerByNode(ctx context.Context, tx domain.Tx, node string) (Peer, error)

	// ReplaceCapabilities sets a hospital's capabilities unless newer ones are stored.
	ReplaceCapabilities(ctx context.Context, tx domain.Tx, peerID uuid.UUID, caps []Capability, at time.Time) error
	Capabilities(ctx context.Context, tx domain.Tx) ([]Capability, error)

	SampleCount(ctx context.Context, tx domain.Tx, task, split string) (int, error)
	Samples(ctx context.Context, tx domain.Tx, task, split string) ([]Sample, error)
	PatientFeatures(ctx context.Context, tx domain.Tx) ([]PatientFeatures, error)

	PendingRuns(ctx context.Context, tx domain.Tx) ([]PendingRun, error)
	RunExists(ctx context.Context, tx domain.Tx, id uuid.UUID) (bool, error)

	InsertSession(ctx context.Context, tx domain.Tx, s Session) error
	Session(ctx context.Context, tx domain.Tx, id uuid.UUID) (Session, error)
	SessionForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Session, error)
	// UpdateSession writes the mutable fields at s.Version; ErrConflict when it moved.
	UpdateSession(ctx context.Context, tx domain.Tx, s Session) error
	ListSessions(ctx context.Context, tx domain.Tx) ([]Session, error)
	// WorkSessions lists sessions that need work on this node: training, or completed and not finished here.
	WorkSessions(ctx context.Context, tx domain.Tx) ([]Session, error)

	UpsertParticipant(ctx context.Context, tx domain.Tx, p Participant) error
	Participants(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) ([]Participant, error)

	// InsertModel stores a model version; a second one for the same round is ignored.
	InsertModel(ctx context.Context, tx domain.Tx, m Model) error
	ModelForRound(ctx context.Context, tx domain.Tx, sessionID uuid.UUID, round int) (Model, error)
	FinalModel(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) (Model, error)
	// ModelHistory lists a session's models without their blobs, oldest first.
	ModelHistory(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) ([]Model, error)

	// InsertUpdate stores an update; false when this hospital already sent one for the round.
	InsertUpdate(ctx context.Context, tx domain.Tx, u Update) (bool, error)
	Updates(ctx context.Context, tx domain.Tx, sessionID uuid.UUID, round int) ([]Update, error)
	ClearUpdateBlobs(ctx context.Context, tx domain.Tx, sessionID uuid.UUID, round int) error

	InsertJob(ctx context.Context, tx domain.Tx, j JobRecord) error
	FinishJob(ctx context.Context, tx domain.Tx, j JobRecord) error
	Jobs(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) ([]JobRecord, error)

	UpsertPrediction(ctx context.Context, tx domain.Tx, p Prediction) error
	PatientPredictions(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]Prediction, error)

	InsertRunLog(ctx context.Context, tx domain.Tx, e LogEntry) error
}

// Config tunes the engine.
type Config struct {
	Node         string        // this node's id
	RoundTimeout time.Duration // per round, default 3 min
	InfoRetry    time.Duration // how often to retry an unavailable trainer, default 1 min
	CapsEvery    time.Duration // how often to send this node's capabilities again, default 10 min
}

type Deps struct {
	Tx       domain.TxRunner
	Repo     Repo
	Audit    domain.Auditor
	Events   domain.Emitter
	Publish  domain.Publisher
	Notifier domain.Notifier
	Clock    domain.Clock
	IDs      domain.IDs
	Trainer  Trainer
	Logger   *slog.Logger
	Config   Config
}

// TrainerInfo is what the trainer reported on `info`.
type TrainerInfo struct {
	Available  bool
	Version    string
	Tasks      []string
	ModelKinds []string
	Error      string
	CheckedAt  time.Time
}

type Service struct {
	d Deps

	mu     sync.Mutex  // guards the fields below: Tick writes them, the API reads them
	info   TrainerInfo // last trainer state
	capsAt time.Time   // when this node's capabilities were last sent
	capsN  int         // training rows they announced
}

func NewService(d Deps) *Service {
	if d.Config.RoundTimeout <= 0 {
		d.Config.RoundTimeout = 3 * time.Minute
	}
	if d.Config.InfoRetry <= 0 {
		d.Config.InfoRetry = time.Minute
	}
	if d.Config.CapsEvery <= 0 {
		d.Config.CapsEvery = 10 * time.Minute
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{d: d}
}

// Overview is this node's trainer state and every hospital's capabilities.
type Overview struct {
	Trainer      TrainerInfo
	Capabilities []Capability
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return Overview{}, err
	}
	caps, err := s.d.Repo.Capabilities(ctx, nil)
	if err != nil {
		return Overview{}, err
	}
	return Overview{Trainer: s.Info(), Capabilities: caps}, nil
}

func (s *Service) List(ctx context.Context) ([]Session, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	return s.d.Repo.ListSessions(ctx, nil)
}

// Detail is a session with its participants, model history and trainer jobs.
type Detail struct {
	Session      Session
	Participants []Participant
	Models       []Model
	Updates      []Update // current round, coordinator only (no blobs)
	Jobs         []JobRecord
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Detail, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return Detail{}, err
	}
	sess, err := s.d.Repo.Session(ctx, nil, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Session: sess}
	if d.Participants, err = s.d.Repo.Participants(ctx, nil, id); err != nil {
		return Detail{}, err
	}
	if d.Models, err = s.d.Repo.ModelHistory(ctx, nil, id); err != nil {
		return Detail{}, err
	}
	if sess.Own() && sess.Status == StatusTraining {
		ups, err := s.d.Repo.Updates(ctx, nil, id, sess.CurrentRound)
		if err != nil {
			return Detail{}, err
		}
		for i := range ups {
			ups[i].Blob = nil
		}
		d.Updates = ups
	}
	if d.Jobs, err = s.d.Repo.Jobs(ctx, nil, id); err != nil {
		return Detail{}, err
	}
	return d, nil
}

// PatientPredictions returns a patient's latest scores.
func (s *Service) PatientPredictions(ctx context.Context, patientID uuid.UUID) ([]Prediction, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	return s.d.Repo.PatientPredictions(ctx, nil, patientID)
}

// Cancel stops a session this node coordinates and tells the participants.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) (Session, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Session{}, err
	}
	now := s.d.Clock.Now()
	var out Session
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		sess, err := s.d.Repo.SessionForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if !sess.Own() {
			return fmt.Errorf("session %s is coordinated by %s: %w", id, sess.Coordinator, domain.ErrForbidden)
		}
		if sess.Status != StatusTraining {
			return fmt.Errorf("session %s is %s: %w", id, sess.Status, domain.ErrConflict)
		}
		if err := s.fail(ctx, tx, &sess, FailCancelled, "Cancelled by "+a.Name, now); err != nil {
			return err
		}
		e := a.Entry(now, "cancelled federated training", sess.Title)
		e.ObjectType, e.ObjectID = "run", &id
		if err := s.d.Audit.Record(ctx, tx, e); err != nil {
			return err
		}
		out = sess
		return nil
	})
	return out, err
}

// Info returns the last trainer state.
func (s *Service) Info() TrainerInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info
}

func (s *Service) setInfo(i TrainerInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.info = i
}

func system(at time.Time, action, target string, runID uuid.UUID) domain.AuditEntry {
	id := runID
	return domain.AuditEntry{ActorName: "System", Action: action, Target: target, At: at, ObjectType: "run", ObjectID: &id}
}

func (s *Service) log(ctx context.Context, tx domain.Tx, runID uuid.UUID, kind, hospital, message string) error {
	return s.d.Repo.InsertRunLog(ctx, tx, LogEntry{
		ID: s.d.IDs.New(), RunID: runID, At: s.d.Clock.Now(), Kind: kind, Hospital: hospital, Message: message,
	})
}

func (s *Service) publish(ctx context.Context, tx domain.Tx, id uuid.UUID) error {
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventRequest, ID: id})
}
