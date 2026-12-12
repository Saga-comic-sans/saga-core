package federated

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Session defaults (docs/federated-learning.md section 7).
const (
	DefaultRounds          = 10
	MaxRounds              = 50
	DefaultMinParticipants = 2
)

// Defaults returns the hyperparameters of a model kind.
func Defaults(kind string) map[string]any {
	switch kind {
	case KindForest:
		return map[string]any{"n_estimators": 20, "max_depth": 6, "min_samples_leaf": 10, "max_total_trees": 100, "seed": 42}
	default:
		return map[string]any{
			"hidden_layers": []int{16}, "activation": "relu", "learning_rate": 0.01, "batch_size": 32,
			"local_epochs": 5, "seed": 42, "clip_norm": 0, "noise_multiplier": 0,
		}
	}
}

// Tick does one pass of the engine: checks the trainer, starts sessions whose
// invitations are settled, trains this node's round, closes rounds it
// coordinates and finishes completed sessions here. Trainer jobs run outside
// transactions; every state change re-reads the session under a row lock.
func (s *Service) Tick(ctx context.Context) error {
	s.refreshInfo(ctx)
	var errs []error
	if err := s.startPending(ctx); err != nil {
		errs = append(errs, fmt.Errorf("start sessions: %w", err))
	}
	sessions, err := s.d.Repo.WorkSessions(ctx, nil)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, sess := range sessions {
		if ctx.Err() != nil {
			break
		}
		if err := s.work(ctx, sess); err != nil {
			errs = append(errs, fmt.Errorf("session %s: %w", sess.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) work(ctx context.Context, sess Session) error {
	if sess.Status == StatusCompleted {
		return s.finishHere(ctx, sess)
	}
	parts, err := s.d.Repo.Participants(ctx, nil, sess.ID)
	if err != nil {
		return err
	}
	if sess.CurrentRound > sess.LocalRound && slices.ContainsFunc(parts, func(p Participant) bool { return p.Self }) {
		if err := s.trainRound(ctx, sess); err != nil {
			return err
		}
	}
	if sess.Own() {
		return s.closeRound(ctx, sess.ID)
	}
	return nil
}

// refreshInfo asks the trainer what it supports, at start and then every
// InfoRetry while it is unavailable, and sends this node's capabilities when
// they change and every CapsEvery (peers that joined later, a reseed).
func (s *Service) refreshInfo(ctx context.Context) {
	now := s.d.Clock.Now()
	info := s.Info()
	if !info.Available && (info.CheckedAt.IsZero() || now.Sub(info.CheckedAt) >= s.d.Config.InfoRetry) {
		info = TrainerInfo{CheckedAt: now}
		var out struct {
			OK             bool     `json:"ok"`
			Error          string   `json:"error"`
			TrainerVersion string   `json:"trainer_version"`
			Tasks          []string `json:"tasks"`
			ModelKinds     []string `json:"model_kinds"`
		}
		if err := s.runJob(ctx, nil, Job{ID: s.d.IDs.New(), Command: CmdInfo}, &out); err != nil {
			info.Error = err.Error()
			s.setInfo(info)
			s.d.Logger.Warn("federated: trainer unavailable", "err", err)
			return
		}
		info.Available, info.Version, info.Tasks, info.ModelKinds = true, out.TrainerVersion, out.Tasks, out.ModelKinds
		s.setInfo(info)
		s.mu.Lock()
		s.capsAt = time.Time{} // announce the new trainer now
		s.mu.Unlock()
	}
	if !info.Available {
		return
	}
	n, err := s.d.Repo.SampleCount(ctx, nil, TaskCriticalRisk, "train")
	if err != nil {
		s.d.Logger.Warn("federated: count samples", "err", err)
		return
	}
	s.mu.Lock()
	due := s.capsAt.IsZero() || n != s.capsN || now.Sub(s.capsAt) >= s.d.Config.CapsEvery
	s.mu.Unlock()
	if !due {
		return
	}
	if err := s.PublishCapabilities(ctx); err != nil {
		s.d.Logger.Warn("federated: publish capabilities", "err", err)
		return
	}
	s.mu.Lock()
	s.capsAt, s.capsN = now, n
	s.mu.Unlock()
}

// PublishCapabilities stores this node's capabilities and sends them to every
// hospital. A node without a trainer or without training rows has none.
func (s *Service) PublishCapabilities(ctx context.Context) error {
	now := s.d.Clock.Now()
	info := s.Info()
	return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		self, err := s.d.Repo.Self(ctx, tx)
		if err != nil {
			return err
		}
		var caps []Capability
		var wire []wireCapability
		if info.Available {
			for _, task := range Tasks {
				if !slices.Contains(info.Tasks, task) {
					continue
				}
				n, err := s.d.Repo.SampleCount(ctx, tx, task, "train")
				if err != nil {
					return err
				}
				if n == 0 {
					continue
				}
				for _, kind := range ModelKinds {
					if !slices.Contains(info.ModelKinds, kind) {
						continue
					}
					caps = append(caps, Capability{PeerID: self.ID, Task: task, ModelKind: kind, TrainerVersion: info.Version, NSamples: n, PublishedAt: now})
					wire = append(wire, wireCapability{Task: task, ModelKind: kind, NSamples: n})
				}
			}
		}
		if err := s.d.Repo.ReplaceCapabilities(ctx, tx, self.ID, caps, now); err != nil {
			return err
		}
		if wire == nil {
			wire = []wireCapability{}
		}
		_, err = s.d.Events.Emit(ctx, tx, domain.PeerEvent{
			Type: EventCapabilities, Aggregate: "fl_capabilities", AggregateID: self.ID, To: []string{"all"},
			Data: capabilitiesPublished{TrainerVersion: info.Version, Capabilities: wire, PublishedAt: now},
		})
		return err
	})
}

// startPending starts the session of every outgoing training run whose
// invitations are settled: every asked hospital answered, enough accepted, or
// the answer deadline passed.
func (s *Service) startPending(ctx context.Context) error {
	runs, err := s.d.Repo.PendingRuns(ctx, nil)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	var errs []error
	for _, r := range runs {
		settled := r.Answered >= r.Asked || len(r.Accepted) >= r.MaxResponders || !now.Before(r.DueAt)
		if !settled {
			continue
		}
		if err := s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error { return s.start(ctx, tx, r, now) }); err != nil {
			errs = append(errs, fmt.Errorf("run %s: %w", r.RunID, err))
		}
	}
	return errors.Join(errs...)
}

// sessionParams reads the training settings from the run's values.
func sessionParams(r PendingRun) (kind string, rounds int, hp map[string]any) {
	kind = strings.TrimSpace(r.Values["model_kind"])
	if !slices.Contains(ModelKinds, kind) {
		kind = KindMLP
	}
	rounds = DefaultRounds
	if v, err := strconv.Atoi(strings.TrimSpace(r.Values["rounds"])); err == nil && v > 0 {
		rounds = min(v, MaxRounds)
	}
	if kind == KindForest {
		rounds = 1
	}
	return kind, rounds, Defaults(kind)
}

func (s *Service) start(ctx context.Context, tx domain.Tx, r PendingRun, now time.Time) error {
	if _, err := s.d.Repo.Session(ctx, tx, r.RunID); err == nil {
		return nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	self, err := s.d.Repo.Self(ctx, tx)
	if err != nil {
		return err
	}
	kind, rounds, hp := sessionParams(r)
	task := r.Task
	if !slices.Contains(Tasks, task) {
		task = TaskCriticalRisk
	}
	protocol := ProtocolFedAvg
	if kind == KindForest {
		protocol = ProtocolMerge
	}
	deadline := now.Add(s.d.Config.RoundTimeout)
	sess := Session{
		ID: r.RunID, Task: task, ModelKind: kind, Protocol: protocol, Hyperparams: hp, Rounds: rounds,
		CurrentRound: 1, MinParticipants: DefaultMinParticipants, RoundTimeoutS: int(s.d.Config.RoundTimeout / time.Second),
		RoundDeadline: &deadline, TrainerVersion: s.Info().Version, Status: StatusTraining, Title: r.Title,
	}
	participants := append([]Peer{self}, r.Accepted...)
	if len(participants) < sess.MinParticipants {
		sess.Status, sess.FailureReason, sess.RoundDeadline = StatusFailed, FailNotEnoughParticipants, nil
	}
	if err := s.d.Repo.InsertSession(ctx, tx, sess); err != nil {
		return err
	}
	nodes := make([]string, 0, len(participants))
	for _, p := range participants {
		if err := s.d.Repo.UpsertParticipant(ctx, tx, Participant{SessionID: sess.ID, PeerID: p.ID}); err != nil {
			return err
		}
		nodes = append(nodes, p.NodeID)
	}
	if sess.Status == StatusFailed {
		if err := s.log(ctx, tx, sess.ID, "fl_failed", "", "Federated training not started: no hospital accepted"); err != nil {
			return err
		}
		return s.publish(ctx, tx, sess.ID)
	}
	to := nodes[1:]
	if err := s.emit(ctx, tx, EventStarted, sess.ID, to, sessionStarted{
		RunID: sess.ID, Task: task, ModelKind: kind, Protocol: protocol, Hyperparams: hp, Rounds: rounds,
		MinParticipants: sess.MinParticipants, RoundTimeoutS: sess.RoundTimeoutS, TrainerVersion: sess.TrainerVersion,
		Participants: nodes,
	}); err != nil {
		return err
	}
	if err := s.emit(ctx, tx, EventRound, sess.ID, to, roundStarted{RunID: sess.ID, Round: 1, GlobalModel: nil, Deadline: deadline}); err != nil {
		return err
	}
	names := make([]string, len(participants))
	for i, p := range participants {
		names[i] = p.Name
	}
	msg := fmt.Sprintf("Federated training started: %s, %d round%s, with %s", kind, rounds, plural(rounds), strings.Join(names, ", "))
	if err := s.log(ctx, tx, sess.ID, "fl_started", "", msg); err != nil {
		return err
	}
	if err := s.d.Audit.Record(ctx, tx, system(now, "started federated training", r.Title, sess.ID)); err != nil {
		return err
	}
	return s.publish(ctx, tx, sess.ID)
}

// trainRound trains this node's update for the session's current round and
// hands it to the coordinator (stored directly when this node coordinates).
func (s *Service) trainRound(ctx context.Context, sess Session) error {
	round := sess.CurrentRound
	files, n, filesErr := s.trainingFiles(ctx, sess.Task)
	inputs := map[string]any{"train": "train.csv", "holdout": "holdout.csv"}
	if filesErr == nil && sess.Protocol == ProtocolFedAvg && round > 1 {
		global, err := s.d.Repo.ModelForRound(ctx, nil, sess.ID, round-1)
		if errors.Is(err, domain.ErrNotFound) {
			return nil // the previous global model has not arrived yet
		}
		if err != nil {
			return err
		}
		files["model_in.json"] = global.Blob
		inputs["model"] = "model_in.json"
	}
	job := Job{ID: s.d.IDs.New(), Command: CmdTrain, Task: sess.Task, ModelKind: sess.ModelKind, Origin: s.d.Config.Node,
		Hyperparams: sess.Hyperparams, Inputs: inputs, Files: files}
	var out struct {
		Model    json.RawMessage `json:"model"`
		NSamples int             `json:"n_samples"`
		Metrics  map[string]any  `json:"metrics"`
	}
	jobErr := filesErr // no rows here: skip the round like a failed training
	if jobErr == nil {
		jobErr = s.runJob(ctx, &sess.ID, job, &out)
	}
	if jobErr == nil {
		jobErr = checkBlob(out.Model, sess.Task)
	}
	if out.NSamples == 0 {
		out.NSamples = n
	}
	return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		cur, err := s.d.Repo.SessionForUpdate(ctx, tx, sess.ID)
		if err != nil {
			return err
		}
		if cur.Status != StatusTraining || cur.CurrentRound != round || cur.LocalRound >= round {
			return nil // the session moved on while training
		}
		cur.LocalRound = round
		if err := s.d.Repo.UpdateSession(ctx, tx, cur); err != nil {
			return err
		}
		if jobErr != nil {
			return s.log(ctx, tx, sess.ID, "fl_train_failed", "",
				fmt.Sprintf("Round %d: local training failed, this hospital skips the round: %v", round, jobErr))
		}
		self, err := s.d.Repo.Self(ctx, tx)
		if err != nil {
			return err
		}
		if cur.Own() {
			if _, err := s.d.Repo.InsertUpdate(ctx, tx, Update{
				SessionID: sess.ID, Round: round, PeerID: self.ID, Blob: out.Model, NSamples: out.NSamples, Metrics: out.Metrics,
				ReceivedAt: s.d.Clock.Now(),
			}); err != nil {
				return err
			}
			ns := out.NSamples
			if err := s.d.Repo.UpsertParticipant(ctx, tx, Participant{SessionID: sess.ID, PeerID: self.ID, NSamples: &ns, LastRound: round}); err != nil {
				return err
			}
		} else {
			if err := s.emit(ctx, tx, EventUpdate, sess.ID, []string{cur.CoordinatorNode}, updateSubmitted{
				RunID: sess.ID, Round: round, Model: out.Model, NSamples: out.NSamples, Metrics: out.Metrics,
			}); err != nil {
				return err
			}
		}
		msg := fmt.Sprintf("Round %d: trained on this hospital's data (%d samples%s)", round, out.NSamples, aucText(out.Metrics))
		if !cur.Own() {
			msg += "; update sent to " + cur.Coordinator
		}
		if err := s.log(ctx, tx, sess.ID, "fl_trained", "", msg); err != nil {
			return err
		}
		return s.publish(ctx, tx, sess.ID)
	})
}

// closeRound aggregates the current round of a session this node coordinates
// once every participant sent its update, or at the deadline with enough of
// them; it gives a round one extra deadline before failing it.
func (s *Service) closeRound(ctx context.Context, id uuid.UUID) error {
	sess, err := s.d.Repo.Session(ctx, nil, id)
	if err != nil || sess.Status != StatusTraining {
		return err
	}
	parts, err := s.d.Repo.Participants(ctx, nil, id)
	if err != nil {
		return err
	}
	ups, err := s.d.Repo.Updates(ctx, nil, id, sess.CurrentRound)
	if err != nil {
		return err
	}
	now := s.d.Clock.Now()
	due := sess.RoundDeadline != nil && !now.Before(*sess.RoundDeadline)
	switch {
	case len(ups) >= len(parts):
	case due && len(ups) >= sess.MinParticipants:
	case due && !sess.Retried:
		return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			cur, err := s.d.Repo.SessionForUpdate(ctx, tx, id)
			if err != nil || cur.CurrentRound != sess.CurrentRound || cur.Status != StatusTraining {
				return err
			}
			deadline := now.Add(time.Duration(cur.RoundTimeoutS) * time.Second)
			cur.Retried, cur.RoundDeadline = true, &deadline
			if err := s.d.Repo.UpdateSession(ctx, tx, cur); err != nil {
				return err
			}
			return s.log(ctx, tx, id, "fl_wait", "", fmt.Sprintf("Round %d: only %d of %d updates by the deadline; waiting once more", cur.CurrentRound, len(ups), len(parts)))
		})
	case due:
		return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			cur, err := s.d.Repo.SessionForUpdate(ctx, tx, id)
			if err != nil || cur.CurrentRound != sess.CurrentRound || cur.Status != StatusTraining {
				return err
			}
			return s.fail(ctx, tx, &cur, FailNotEnoughUpdates,
				fmt.Sprintf("Round %d: only %d of %d updates after two deadlines; training stopped", cur.CurrentRound, len(ups), len(parts)), now)
		})
	default:
		return nil
	}
	return s.aggregate(ctx, sess, ups, parts)
}

func (s *Service) aggregate(ctx context.Context, sess Session, ups []Update, parts []Participant) error {
	round := sess.CurrentRound
	files := map[string][]byte{}
	list := make([]map[string]any, 0, len(ups))
	total := 0
	for _, u := range ups {
		name := "updates/" + u.Node + ".json"
		files[name] = u.Blob
		list = append(list, map[string]any{"file": name, "n_samples": u.NSamples})
		total += u.NSamples
	}
	inputs := map[string]any{"updates": list}
	if round > 1 {
		if prev, err := s.d.Repo.ModelForRound(ctx, nil, sess.ID, round-1); err == nil {
			files["model_in.json"] = prev.Blob
			inputs["model"] = "model_in.json"
		}
	}
	var out struct {
		Model json.RawMessage `json:"model"`
	}
	jobErr := s.runJob(ctx, &sess.ID, Job{ID: s.d.IDs.New(), Command: CmdAggregate, Task: sess.Task, ModelKind: sess.ModelKind,
		Origin: s.d.Config.Node, Hyperparams: sess.Hyperparams, Inputs: inputs, Files: files}, &out)
	if jobErr == nil {
		jobErr = checkBlob(out.Model, sess.Task)
	}
	metrics := roundMetrics(ups, total)
	now := s.d.Clock.Now()
	return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		cur, err := s.d.Repo.SessionForUpdate(ctx, tx, sess.ID)
		if err != nil || cur.Status != StatusTraining || cur.CurrentRound != round {
			return err
		}
		if jobErr != nil {
			return s.fail(ctx, tx, &cur, FailTrainer, fmt.Sprintf("Round %d: aggregation failed: %v", round, jobErr), now)
		}
		final := round >= cur.Rounds
		if err := s.d.Repo.InsertModel(ctx, tx, Model{
			ID: s.d.IDs.New(), SessionID: cur.ID, Round: round, Blob: out.Model, Metrics: metrics, IsFinal: final, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := s.d.Repo.ClearUpdateBlobs(ctx, tx, cur.ID, round); err != nil {
			return err
		}
		line := fmt.Sprintf("Round %d of %d aggregated from %d hospital%s (%d samples)", round, cur.Rounds, len(ups), plural(len(ups)), total)
		if err := s.log(ctx, tx, cur.ID, "fl_round_done", "", line); err != nil {
			return err
		}
		to := others(parts)
		if final {
			cur.Status, cur.RoundDeadline = StatusCompleted, nil
			if err := s.d.Repo.UpdateSession(ctx, tx, cur); err != nil {
				return err
			}
			if err := s.emit(ctx, tx, EventCompleted, cur.ID, to, sessionCompleted{
				RunID: cur.ID, FinalModel: out.Model, RoundsDone: round, Metrics: metrics,
			}); err != nil {
				return err
			}
			if err := s.log(ctx, tx, cur.ID, "fl_completed", "", "Federated training completed; final model sent to the participants. Mark the request fulfilled when done."); err != nil {
				return err
			}
			if err := s.d.Audit.Record(ctx, tx, system(now, "completed federated training", cur.Title, cur.ID)); err != nil {
				return err
			}
			return s.publish(ctx, tx, cur.ID)
		}
		deadline := now.Add(time.Duration(cur.RoundTimeoutS) * time.Second)
		cur.CurrentRound, cur.RoundDeadline, cur.Retried = round+1, &deadline, false
		if err := s.d.Repo.UpdateSession(ctx, tx, cur); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, EventRound, cur.ID, to, roundStarted{RunID: cur.ID, Round: round + 1, GlobalModel: out.Model, Deadline: deadline}); err != nil {
			return err
		}
		return s.publish(ctx, tx, cur.ID)
	})
}

// roundMetrics summarises a round's updates: the sample-weighted mean of the
// hospitals' holdout AUC.
func roundMetrics(ups []Update, total int) map[string]any {
	m := map[string]any{"contributors": len(ups), "n_samples": total}
	sum, weight := 0.0, 0
	for _, u := range ups {
		if v, ok := u.Metrics["holdout_auc"].(float64); ok {
			sum += v * float64(u.NSamples)
			weight += u.NSamples
		}
	}
	if weight > 0 {
		m["holdout_auc"] = sum / float64(weight)
	}
	return m
}

// finishHere runs once per completed session on this node: it compares a
// model trained on this hospital's data alone with the federated one, then
// scores this hospital's own patients with the federated model.
func (s *Service) finishHere(ctx context.Context, sess Session) error {
	final, err := s.d.Repo.FinalModel(ctx, nil, sess.ID)
	if err != nil {
		return err
	}
	cmp := Comparison{}
	var errs []string
	files, _, err := s.trainingFiles(ctx, sess.Task)
	if err != nil {
		// no rows here (a hospital that only predicts): no comparison, still score the patients
		errs = append(errs, "compare: "+err.Error())
		files = map[string][]byte{}
	}
	if test, err := s.samplesCSV(ctx, sess.Task, "network_test"); err == nil && test != nil {
		files["test.csv"] = test
	}
	_, hasTest := files["test.csv"]
	withTest := func(in map[string]any) map[string]any {
		if hasTest {
			in["test"] = "test.csv"
		}
		return in
	}
	if _, hasRows := files["train.csv"]; hasRows {
		cmp.AloneHoldoutAUC, cmp.AloneTestAUC, err = s.trainAlone(ctx, sess, files, withTest)
		if err != nil {
			errs = append(errs, "alone: "+err.Error())
		}
		cmp.FederatedHoldoutAUC, cmp.FederatedTestAUC, err = s.evaluate(ctx, sess, final, files, withTest)
		if err != nil {
			errs = append(errs, "federated: "+err.Error())
		}
	}
	preds, err := s.predict(ctx, sess, final)
	if err != nil {
		errs = append(errs, "predict: "+err.Error())
	}
	cmp.Predicted = len(preds)
	cmp.Error = strings.Join(errs, "; ")
	now := s.d.Clock.Now()
	return s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		cur, err := s.d.Repo.SessionForUpdate(ctx, tx, sess.ID)
		if err != nil || cur.LocalDone {
			return err
		}
		for _, p := range preds {
			p.ModelID, p.SessionID, p.Task, p.ComputedAt = final.ID, sess.ID, sess.Task, now
			if err := s.d.Repo.UpsertPrediction(ctx, tx, p); err != nil {
				return err
			}
		}
		cur.LocalDone, cur.Comparison = true, cmp
		if err := s.d.Repo.UpdateSession(ctx, tx, cur); err != nil {
			return err
		}
		line := fmt.Sprintf("This hospital: alone %s vs federated %s on the network test set; %d patient%s scored",
			aucOrDash(cmp.AloneTestAUC), aucOrDash(cmp.FederatedTestAUC), len(preds), plural(len(preds)))
		if err := s.log(ctx, tx, sess.ID, "fl_compared", "", line); err != nil {
			return err
		}
		if err := s.d.Audit.Record(ctx, tx, system(now, "computed federated predictions",
			fmt.Sprintf("%s: %d patients (%s)", cur.Title, len(preds), cur.Task), sess.ID)); err != nil {
			return err
		}
		id := sess.ID
		if err := s.d.Notifier.Notify(ctx, tx, domain.Notice{
			Kind: domain.NoticeRequest, Title: "Federated training completed: " + cur.Title,
			Body: line + ".", Href: "/federated/" + id.String(), RunID: &id,
		}); err != nil {
			return err
		}
		return s.publish(ctx, tx, sess.ID)
	})
}

// trainAlone trains the session's model kind on this hospital's rows only,
// with the same total effort, and returns its holdout and test AUC.
func (s *Service) trainAlone(ctx context.Context, sess Session, files map[string][]byte, withTest func(map[string]any) map[string]any) (holdout, test *float64, err error) {
	hp := map[string]any{}
	for k, v := range sess.Hyperparams {
		hp[k] = v
	}
	if sess.Protocol == ProtocolFedAvg {
		hp["local_epochs"] = intOf(hp["local_epochs"], 5) * sess.Rounds
	}
	var out struct {
		Metrics map[string]any `json:"metrics"`
	}
	if err := s.runJob(ctx, &sess.ID, Job{ID: s.d.IDs.New(), Command: CmdTrain, Task: sess.Task, ModelKind: sess.ModelKind,
		Origin: s.d.Config.Node, Hyperparams: hp, Inputs: withTest(map[string]any{"train": "train.csv", "holdout": "holdout.csv"}),
		Files: files}, &out); err != nil {
		return nil, nil, err
	}
	return floatOf(out.Metrics["holdout_auc"]), floatOf(out.Metrics["test_auc"]), nil
}

// evaluate scores the final model on this hospital's holdout rows and the test set.
func (s *Service) evaluate(ctx context.Context, sess Session, final Model, files map[string][]byte, withTest func(map[string]any) map[string]any) (holdout, test *float64, err error) {
	evalFiles := map[string][]byte{"model.json": final.Blob, "holdout.csv": files["holdout.csv"]}
	if t, ok := files["test.csv"]; ok {
		evalFiles["test.csv"] = t
	}
	var out struct {
		Metrics map[string]any `json:"metrics"`
	}
	if err := s.runJob(ctx, &sess.ID, Job{ID: s.d.IDs.New(), Command: CmdEvaluate, Task: sess.Task, ModelKind: sess.ModelKind,
		Origin: s.d.Config.Node, Inputs: withTest(map[string]any{"model": "model.json", "holdout": "holdout.csv"}),
		Files: evalFiles}, &out); err != nil {
		return nil, nil, err
	}
	return floatOf(out.Metrics["auc"]), floatOf(out.Metrics["test_auc"]), nil
}

func (s *Service) predict(ctx context.Context, sess Session, final Model) ([]Prediction, error) {
	feats, err := s.d.Repo.PatientFeatures(ctx, nil)
	if err != nil || len(feats) == 0 {
		return nil, err
	}
	var out struct {
		Predictions []struct {
			RowID string  `json:"row_id"`
			Score float64 `json:"score"`
		} `json:"predictions"`
	}
	files := map[string][]byte{"model.json": final.Blob, "predict.csv": predictCSV(feats)}
	if err := s.runJob(ctx, &sess.ID, Job{ID: s.d.IDs.New(), Command: CmdPredict, Task: sess.Task, ModelKind: sess.ModelKind,
		Origin: s.d.Config.Node, Inputs: map[string]any{"model": "model.json", "predict": "predict.csv"}, Files: files}, &out); err != nil {
		return nil, err
	}
	preds := make([]Prediction, 0, len(out.Predictions))
	for _, p := range out.Predictions {
		id, err := uuid.Parse(p.RowID)
		if err != nil || p.Score < 0 || p.Score > 1 {
			continue
		}
		preds = append(preds, Prediction{PatientID: id, Score: p.Score})
	}
	return preds, nil
}

// runJob runs a trainer job, records it, and decodes a successful result into out.
func (s *Service) runJob(ctx context.Context, sessionID *uuid.UUID, job Job, out any) error {
	if s.d.Trainer == nil {
		return ErrTrainerUnavailable
	}
	rec := JobRecord{ID: job.ID, SessionID: sessionID, Command: job.Command, Status: "running", StartedAt: s.d.Clock.Now()}
	record := job.Command != CmdInfo // info runs every minute while the trainer is down: not worth a row each
	if record {
		if err := s.d.Repo.InsertJob(ctx, nil, rec); err != nil {
			return err
		}
	}
	res, runErr := s.d.Trainer.Run(ctx, job)
	finished := s.d.Clock.Now()
	rec.FinishedAt, rec.LogTail = &finished, res.LogTail
	code := res.ExitCode
	rec.ExitCode = &code
	err := runErr
	if err == nil {
		err = decodeResult(res, out)
	}
	switch {
	case errors.Is(runErr, ErrTrainerTimeout):
		rec.Status = "timeout"
	case err != nil:
		rec.Status = "failed"
	default:
		rec.Status = "ok"
	}
	if err != nil {
		rec.Error = err.Error()
	}
	if errors.Is(runErr, ErrTrainerUnavailable) && job.Command != CmdInfo {
		// the trainer went away: ask again on the next ticks and withdraw the capabilities meanwhile
		s.setInfo(TrainerInfo{Error: runErr.Error(), CheckedAt: finished})
		if perr := s.PublishCapabilities(context.WithoutCancel(ctx)); perr != nil {
			s.d.Logger.Warn("federated: withdraw capabilities", "err", perr)
		}
	}
	if !record {
		return err
	}
	if ferr := s.d.Repo.FinishJob(context.WithoutCancel(ctx), nil, rec); ferr != nil {
		s.d.Logger.Warn("federated: record job", "job", job.ID, "err", ferr)
	}
	return err
}

func decodeResult(res Result, out any) error {
	if len(res.Output) == 0 {
		return fmt.Errorf("trainer exited %d without a result", res.ExitCode)
	}
	var head struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(res.Output, &head); err != nil {
		return fmt.Errorf("trainer result: %w", err)
	}
	if !head.OK || res.ExitCode != 0 {
		msg := head.Error
		if msg == "" {
			msg = "no message"
		}
		return fmt.Errorf("trainer exited %d: %s", res.ExitCode, msg)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res.Output, out)
}

func floatOf(v any) *float64 {
	if f, ok := v.(float64); ok {
		return &f
	}
	return nil
}

func intOf(v any, def int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return def
}

func aucOrDash(v *float64) string {
	if v == nil {
		return "-"
	}
	return "AUC " + strconv.FormatFloat(*v, 'f', 3, 64)
}
