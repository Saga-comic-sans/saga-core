package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/federated"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func (s *Store) FederatedRepo() federated.Repo { return federatedRepo{s} }

type federatedRepo struct{ *Store }

func (r federatedRepo) Self(ctx context.Context, tx domain.Tx) (federated.Peer, error) {
	p, err := r.Q(tx).FLSelfPeer(ctx)
	if err != nil {
		return federated.Peer{}, mapErr(err)
	}
	return federated.Peer{ID: p.ID, NodeID: p.NodeID, Name: p.Name, IsSelf: true}, nil
}

func (r federatedRepo) PeerByNode(ctx context.Context, tx domain.Tx, node string) (federated.Peer, error) {
	p, err := r.Q(tx).FLPeerByNode(ctx, node)
	if err != nil {
		return federated.Peer{}, mapErr(err)
	}
	return federated.Peer{ID: p.ID, NodeID: p.NodeID, Name: p.Name, IsSelf: p.IsSelf}, nil
}

func (r federatedRepo) ReplaceCapabilities(ctx context.Context, tx domain.Tx, peerID uuid.UUID, caps []federated.Capability, at time.Time) error {
	q := r.Q(tx)
	newer, err := q.FLCapabilitiesNewer(ctx, sqlc.FLCapabilitiesNewerParams{PeerID: peerID, PublishedAt: at})
	if err != nil || newer {
		return mapErr(err)
	}
	if err := q.DeleteFLCapabilities(ctx, peerID); err != nil {
		return mapErr(err)
	}
	for _, c := range caps {
		if err := q.InsertFLCapability(ctx, sqlc.InsertFLCapabilityParams{
			PeerID: peerID, Task: c.Task, ModelKind: c.ModelKind, TrainerVersion: c.TrainerVersion,
			NSamples: int32(max(c.NSamples, 0)), PublishedAt: at,
		}); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (r federatedRepo) Capabilities(ctx context.Context, tx domain.Tx) ([]federated.Capability, error) {
	rows, err := r.Q(tx).ListFLCapabilities(ctx)
	out := make([]federated.Capability, len(rows))
	for i, c := range rows {
		out[i] = federated.Capability{
			PeerID: c.PeerID, Node: c.NodeID, Hospital: c.Name, Self: c.IsSelf, Task: c.Task, ModelKind: c.ModelKind,
			TrainerVersion: c.TrainerVersion, NSamples: int(c.NSamples), PublishedAt: c.PublishedAt,
		}
	}
	return out, mapErr(err)
}

func (r federatedRepo) SampleCount(ctx context.Context, tx domain.Tx, task, split string) (int, error) {
	n, err := r.Q(tx).CountFLSamples(ctx, sqlc.CountFLSamplesParams{Task: task, Split: split})
	return int(n), mapErr(err)
}

func (r federatedRepo) Samples(ctx context.Context, tx domain.Tx, task, split string) ([]federated.Sample, error) {
	rows, err := r.Q(tx).ListFLSamples(ctx, sqlc.ListFLSamplesParams{Task: task, Split: split})
	out := make([]federated.Sample, len(rows))
	for i, s := range rows {
		out[i] = federated.Sample{
			Age: f64(s.Age), Sex: s.Sex, Department: s.DepartmentID, HeartRate: f64(s.HeartRate),
			SystolicBP: f64(s.SystolicBp), SpO2: f64(s.Spo2), Temperature: f64(s.Temperature), RespRate: f64(s.RespRate),
			Label: s.Label,
		}
	}
	return out, mapErr(err)
}

// f64 widens a real column without float32 noise (36.6 stays 36.6).
func f64(v float32) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
	return f
}

// vital parses the leading number of a vital's text value ("120/80" gives 120); nil when there is none.
func vital(s string) *float64 {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil
	}
	return &v
}

func (r federatedRepo) PatientFeatures(ctx context.Context, tx domain.Tx) ([]federated.PatientFeatures, error) {
	rows, err := r.Q(tx).FLPatientFeatures(ctx)
	out := make([]federated.PatientFeatures, len(rows))
	for i, p := range rows {
		out[i] = federated.PatientFeatures{
			PatientID: p.ID, Age: float64(p.Age), Sex: p.Sex, Department: p.DepartmentID,
			HeartRate: vital(p.HeartRate), SystolicBP: vital(p.BloodPressure), SpO2: vital(p.Spo2),
			Temperature: vital(p.Temperature),
		}
	}
	return out, mapErr(err)
}

func (r federatedRepo) PendingRuns(ctx context.Context, tx domain.Tx) ([]federated.PendingRun, error) {
	q := r.Q(tx)
	rows, err := q.FLPendingRuns(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]federated.PendingRun, 0, len(rows))
	for _, row := range rows {
		values := map[string]string{}
		if err := json.Unmarshal(row.Values, &values); err != nil {
			return nil, fmt.Errorf("run %s values: %w", row.ID, err)
		}
		peers, err := q.FLAcceptedPeers(ctx, row.ID)
		if err != nil {
			return nil, mapErr(err)
		}
		accepted := make([]federated.Peer, len(peers))
		for i, p := range peers {
			accepted[i] = federated.Peer{ID: p.ID, NodeID: p.NodeID, Name: p.Name}
		}
		out = append(out, federated.PendingRun{
			RunID: row.ID, Title: row.Title, Task: row.Resource, Values: values, Status: row.Status, DueAt: row.DueAt,
			Asked: int(row.Asked), Answered: int(row.Answered), MaxResponders: int(row.MaxResponders), Accepted: accepted,
		})
	}
	return out, nil
}

func (r federatedRepo) RunExists(ctx context.Context, tx domain.Tx, id uuid.UUID) (bool, error) {
	ok, err := r.Q(tx).FLRunExists(ctx, id)
	return ok, mapErr(err)
}

func optText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func jsonObject(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if string(b) == "null" {
		return []byte("{}"), nil
	}
	return b, nil
}

func (r federatedRepo) InsertSession(ctx context.Context, tx domain.Tx, s federated.Session) error {
	hp, err := jsonObject(s.Hyperparams)
	if err != nil {
		return err
	}
	created := s.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	return mapErr(r.Q(tx).InsertFLSession(ctx, sqlc.InsertFLSessionParams{
		ID: s.ID, OriginPeerID: pgUUID(s.OriginPeerID), Task: s.Task, ModelKind: s.ModelKind, Protocol: s.Protocol,
		Hyperparams: hp, Rounds: int32(s.Rounds), CurrentRound: int32(s.CurrentRound),
		MinParticipants: int32(s.MinParticipants), RoundTimeoutS: int32(s.RoundTimeoutS),
		RoundDeadline: pgTime(s.RoundDeadline), Retried: s.Retried, TrainerVersion: s.TrainerVersion, Status: s.Status,
		FailureReason: optText(s.FailureReason), CreatedAt: created,
	}))
}

// flSessionRow is the shape shared by GetFLSession, ListFLSessions and FLWorkSessions.
type flSessionRow = sqlc.GetFLSessionRow

func toFLSession(r flSessionRow) (federated.Session, error) {
	s := federated.Session{
		ID: r.ID, OriginPeerID: fromPgUUID(r.OriginPeerID), Task: r.Task, ModelKind: r.ModelKind, Protocol: r.Protocol,
		Rounds: int(r.Rounds), CurrentRound: int(r.CurrentRound), MinParticipants: int(r.MinParticipants),
		RoundTimeoutS: int(r.RoundTimeoutS), RoundDeadline: fromPgTime(r.RoundDeadline), Retried: r.Retried,
		TrainerVersion: r.TrainerVersion, Status: r.Status, FailureReason: deref(r.FailureReason),
		LocalRound: int(r.LocalRound), LocalDone: r.LocalDone, Version: r.Version, CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt, Title: r.Title, Coordinator: r.Coordinator, CoordinatorNode: r.CoordinatorNode,
	}
	if err := json.Unmarshal(r.Hyperparams, &s.Hyperparams); err != nil {
		return s, fmt.Errorf("session %s hyperparams: %w", r.ID, err)
	}
	if err := json.Unmarshal(r.Comparison, &s.Comparison); err != nil {
		return s, fmt.Errorf("session %s comparison: %w", r.ID, err)
	}
	return s, nil
}

func (r federatedRepo) Session(ctx context.Context, tx domain.Tx, id uuid.UUID) (federated.Session, error) {
	row, err := r.Q(tx).GetFLSession(ctx, id)
	if err != nil {
		return federated.Session{}, mapErr(err)
	}
	return toFLSession(row)
}

func (r federatedRepo) SessionForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (federated.Session, error) {
	if err := r.Q(tx).LockFLSession(ctx, id); err != nil {
		return federated.Session{}, mapErr(err)
	}
	return r.Session(ctx, tx, id)
}

func (r federatedRepo) UpdateSession(ctx context.Context, tx domain.Tx, s federated.Session) error {
	cmp, err := json.Marshal(s.Comparison)
	if err != nil {
		return err
	}
	n, err := r.Q(tx).UpdateFLSession(ctx, sqlc.UpdateFLSessionParams{
		CurrentRound: int32(s.CurrentRound), RoundDeadline: pgTime(s.RoundDeadline), Retried: s.Retried,
		TrainerVersion: s.TrainerVersion, Status: s.Status, FailureReason: optText(s.FailureReason),
		LocalRound: int32(s.LocalRound), LocalDone: s.LocalDone, Comparison: cmp, UpdatedAt: time.Now(),
		ID: s.ID, Version: s.Version,
	})
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return fmt.Errorf("federated session %s changed meanwhile: %w", s.ID, domain.ErrConflict)
	}
	return nil
}

func toFLSessions[T any](rows []T, conv func(T) flSessionRow) ([]federated.Session, error) {
	out := make([]federated.Session, len(rows))
	for i, row := range rows {
		s, err := toFLSession(conv(row))
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

func (r federatedRepo) ListSessions(ctx context.Context, tx domain.Tx) ([]federated.Session, error) {
	rows, err := r.Q(tx).ListFLSessions(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	return toFLSessions(rows, func(r sqlc.ListFLSessionsRow) flSessionRow { return flSessionRow(r) })
}

func (r federatedRepo) WorkSessions(ctx context.Context, tx domain.Tx) ([]federated.Session, error) {
	rows, err := r.Q(tx).FLWorkSessions(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	return toFLSessions(rows, func(r sqlc.FLWorkSessionsRow) flSessionRow { return flSessionRow(r) })
}

func optInt32(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v)
	return &n
}

func fromInt32(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func (r federatedRepo) UpsertParticipant(ctx context.Context, tx domain.Tx, p federated.Participant) error {
	return mapErr(r.Q(tx).UpsertFLParticipant(ctx, sqlc.UpsertFLParticipantParams{
		SessionID: p.SessionID, PeerID: p.PeerID, NSamples: optInt32(p.NSamples), LastRound: int32(p.LastRound),
	}))
}

func (r federatedRepo) Participants(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) ([]federated.Participant, error) {
	rows, err := r.Q(tx).ListFLParticipants(ctx, sessionID)
	out := make([]federated.Participant, len(rows))
	for i, p := range rows {
		out[i] = federated.Participant{
			SessionID: p.SessionID, PeerID: p.PeerID, Node: p.NodeID, Name: p.Name, Self: p.IsSelf,
			NSamples: fromInt32(p.NSamples), LastRound: int(p.LastRound),
		}
	}
	return out, mapErr(err)
}

func metricsOf(raw []byte) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m) // a jsonb object column; a bad value only loses the metrics
	return m
}

func toModel(m sqlc.FlModel) federated.Model {
	return federated.Model{
		ID: m.ID, SessionID: m.SessionID, OriginPeerID: fromPgUUID(m.OriginPeerID), Round: int(m.Round),
		Blob: json.RawMessage(m.Blob), Metrics: metricsOf(m.Metrics), IsFinal: m.IsFinal, CreatedAt: m.CreatedAt,
	}
}

func (r federatedRepo) InsertModel(ctx context.Context, tx domain.Tx, m federated.Model) error {
	metrics, err := jsonObject(m.Metrics)
	if err != nil {
		return err
	}
	created := m.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	return mapErr(r.Q(tx).InsertFLModel(ctx, sqlc.InsertFLModelParams{
		ID: m.ID, SessionID: m.SessionID, OriginPeerID: pgUUID(m.OriginPeerID), Round: int32(m.Round),
		Blob: []byte(m.Blob), Metrics: metrics, IsFinal: m.IsFinal, CreatedAt: created,
	}))
}

func (r federatedRepo) ModelForRound(ctx context.Context, tx domain.Tx, sessionID uuid.UUID, round int) (federated.Model, error) {
	m, err := r.Q(tx).GetFLModelForRound(ctx, sqlc.GetFLModelForRoundParams{SessionID: sessionID, Round: int32(round)})
	if err != nil {
		return federated.Model{}, mapErr(err)
	}
	return toModel(m), nil
}

func (r federatedRepo) FinalModel(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) (federated.Model, error) {
	m, err := r.Q(tx).GetFLFinalModel(ctx, sessionID)
	if err != nil {
		return federated.Model{}, mapErr(err)
	}
	return toModel(m), nil
}

func (r federatedRepo) ModelHistory(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) ([]federated.Model, error) {
	rows, err := r.Q(tx).ListFLModelHistory(ctx, sessionID)
	out := make([]federated.Model, len(rows))
	for i, m := range rows {
		out[i] = federated.Model{
			ID: m.ID, SessionID: m.SessionID, OriginPeerID: fromPgUUID(m.OriginPeerID), Round: int(m.Round),
			Metrics: metricsOf(m.Metrics), IsFinal: m.IsFinal, CreatedAt: m.CreatedAt,
		}
	}
	return out, mapErr(err)
}

func (r federatedRepo) InsertUpdate(ctx context.Context, tx domain.Tx, u federated.Update) (bool, error) {
	metrics, err := jsonObject(u.Metrics)
	if err != nil {
		return false, err
	}
	received := u.ReceivedAt
	if received.IsZero() {
		received = time.Now()
	}
	n, err := r.Q(tx).InsertFLUpdate(ctx, sqlc.InsertFLUpdateParams{
		SessionID: u.SessionID, Round: int32(u.Round), PeerID: u.PeerID, Blob: []byte(u.Blob),
		NSamples: int32(u.NSamples), Metrics: metrics, ReceivedAt: received,
	})
	return n > 0, mapErr(err)
}

func (r federatedRepo) Updates(ctx context.Context, tx domain.Tx, sessionID uuid.UUID, round int) ([]federated.Update, error) {
	rows, err := r.Q(tx).ListFLUpdates(ctx, sqlc.ListFLUpdatesParams{SessionID: sessionID, Round: int32(round)})
	out := make([]federated.Update, len(rows))
	for i, u := range rows {
		out[i] = federated.Update{
			SessionID: u.SessionID, Round: int(u.Round), PeerID: u.PeerID, Node: u.NodeID, Blob: json.RawMessage(u.Blob),
			NSamples: int(u.NSamples), Metrics: metricsOf(u.Metrics), ReceivedAt: u.ReceivedAt,
		}
	}
	return out, mapErr(err)
}

func (r federatedRepo) ClearUpdateBlobs(ctx context.Context, tx domain.Tx, sessionID uuid.UUID, round int) error {
	return mapErr(r.Q(tx).ClearFLUpdateBlobs(ctx, sqlc.ClearFLUpdateBlobsParams{SessionID: sessionID, Round: int32(round)}))
}

func (r federatedRepo) InsertJob(ctx context.Context, tx domain.Tx, j federated.JobRecord) error {
	return mapErr(r.Q(tx).InsertFLJob(ctx, sqlc.InsertFLJobParams{
		ID: j.ID, SessionID: pgUUID(j.SessionID), Command: j.Command, Status: j.Status, StartedAt: j.StartedAt,
	}))
}

func (r federatedRepo) FinishJob(ctx context.Context, tx domain.Tx, j federated.JobRecord) error {
	return mapErr(r.Q(tx).FinishFLJob(ctx, sqlc.FinishFLJobParams{
		Status: j.Status, ExitCode: optInt32(j.ExitCode), LogTail: j.LogTail, Error: j.Error,
		FinishedAt: pgTime(j.FinishedAt), ID: j.ID,
	}))
}

func (r federatedRepo) Jobs(ctx context.Context, tx domain.Tx, sessionID uuid.UUID) ([]federated.JobRecord, error) {
	rows, err := r.Q(tx).ListFLJobs(ctx, pgtype.UUID{Bytes: sessionID, Valid: true})
	out := make([]federated.JobRecord, len(rows))
	for i, j := range rows {
		out[i] = federated.JobRecord{
			ID: j.ID, SessionID: fromPgUUID(j.SessionID), Command: j.Command, Status: j.Status,
			ExitCode: fromInt32(j.ExitCode), LogTail: j.LogTail, Error: j.Error, StartedAt: j.StartedAt,
			FinishedAt: fromPgTime(j.FinishedAt),
		}
	}
	return out, mapErr(err)
}

func (r federatedRepo) UpsertPrediction(ctx context.Context, tx domain.Tx, p federated.Prediction) error {
	return mapErr(r.Q(tx).UpsertFLPrediction(ctx, sqlc.UpsertFLPredictionParams{
		PatientID: p.PatientID, Task: p.Task, ModelID: p.ModelID, SessionID: p.SessionID,
		Score: float32(min(max(p.Score, 0), 1)), ComputedAt: p.ComputedAt,
	}))
}

func (r federatedRepo) PatientPredictions(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]federated.Prediction, error) {
	rows, err := r.Q(tx).ListFLPatientPredictions(ctx, patientID)
	out := make([]federated.Prediction, len(rows))
	for i, p := range rows {
		out[i] = federated.Prediction{
			PatientID: p.PatientID, Task: p.Task, ModelID: p.ModelID, SessionID: p.SessionID, Score: f64(p.Score),
			ComputedAt: p.ComputedAt, ModelKind: p.ModelKind, Round: int(p.Round), Title: p.Title,
		}
	}
	return out, mapErr(err)
}

func (r federatedRepo) InsertRunLog(ctx context.Context, tx domain.Tx, e federated.LogEntry) error {
	return mapErr(r.Q(tx).InsertRunEvent(ctx, sqlc.InsertRunEventParams{
		ID: e.ID, RunID: e.RunID, At: e.At, Kind: e.Kind, Hospital: e.Hospital, Message: e.Message,
	}))
}
