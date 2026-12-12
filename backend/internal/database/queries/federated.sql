-- Federated learning (docs/federated-learning.md).

-- name: FLSelfPeer :one
SELECT id, node_id, name FROM peers WHERE is_self;

-- name: FLPeerByNode :one
SELECT id, node_id, name, is_self FROM peers WHERE node_id = $1;

-- name: DeleteFLCapabilities :exec
DELETE FROM fl_capabilities WHERE peer_id = $1;

-- name: FLCapabilitiesNewer :one
SELECT EXISTS (SELECT 1 FROM fl_capabilities WHERE peer_id = @peer_id AND published_at > @published_at);

-- name: InsertFLCapability :exec
INSERT INTO fl_capabilities (peer_id, task, model_kind, trainer_version, n_samples, published_at)
VALUES (@peer_id, @task, @model_kind, @trainer_version, @n_samples, @published_at)
ON CONFLICT (peer_id, task, model_kind) DO UPDATE SET
    trainer_version = EXCLUDED.trainer_version, n_samples = EXCLUDED.n_samples, published_at = EXCLUDED.published_at;

-- name: ListFLCapabilities :many
SELECT c.peer_id, p.node_id, p.name, p.is_self, c.task, c.model_kind, c.trainer_version, c.n_samples, c.published_at
FROM fl_capabilities c JOIN peers p ON p.id = c.peer_id
WHERE p.removed_at IS NULL
ORDER BY p.is_self DESC, p.name, c.task, c.model_kind
LIMIT 500;

-- name: CountFLSamples :one
SELECT count(*)::int FROM fl_samples WHERE task = @task AND split = @split;

-- name: ListFLSamples :many
SELECT age, sex, department_id, heart_rate, systolic_bp, spo2, temperature, resp_rate, label
FROM fl_samples WHERE task = @task AND split = @split
ORDER BY id
LIMIT 20000;

-- name: InsertFLSample :exec
INSERT INTO fl_samples (id, task, split, age, sex, department_id, heart_rate, systolic_bp, spo2, temperature, resp_rate, label)
VALUES (@id, @task, @split, @age, @sex, @department_id, @heart_rate, @systolic_bp, @spo2, @temperature, @resp_rate, @label)
ON CONFLICT (id) DO NOTHING;

-- name: FLPatientFeatures :many
-- This hospital's own current patients with their latest vitals (raw text; the
-- caller parses them).
SELECT p.id, extract(year FROM age(p.dob))::int AS age, p.sex, p.department_id,
       coalesce(hr.value, '')::text AS heart_rate, coalesce(bp.value, '')::text AS blood_pressure,
       coalesce(sp.value, '')::text AS spo2, coalesce(tp.value, '')::text AS temperature
FROM patients p
LEFT JOIN LATERAL (SELECT value FROM vitals WHERE patient_id = p.id AND label = 'Heart rate' ORDER BY taken_at DESC LIMIT 1) hr ON true
LEFT JOIN LATERAL (SELECT value FROM vitals WHERE patient_id = p.id AND label = 'Blood pressure' ORDER BY taken_at DESC LIMIT 1) bp ON true
LEFT JOIN LATERAL (SELECT value FROM vitals WHERE patient_id = p.id AND label = 'SpO₂' ORDER BY taken_at DESC LIMIT 1) sp ON true
LEFT JOIN LATERAL (SELECT value FROM vitals WHERE patient_id = p.id AND label = 'Temperature' ORDER BY taken_at DESC LIMIT 1) tp ON true
WHERE p.origin_peer_id IS NULL AND p.merged_into_id IS NULL AND p.status <> 'discharged'
ORDER BY p.id
LIMIT 5000;

-- name: FLPendingRuns :many
-- Outgoing training runs of this node that have no session yet.
SELECT r.id, r.title, w.resource, r."values", r.status, r.due_at, w.max_responders,
       cardinality(r.to_peer_ids)::int AS asked,
       (SELECT count(*) FROM run_responses rr WHERE rr.run_id = r.id AND rr.peer_id <> self.id)::int AS answered
FROM workflow_runs r
JOIN workflows w ON w.id = r.workflow_id
CROSS JOIN (SELECT id FROM peers WHERE is_self) self
WHERE w.resource_type = 'model' AND r.from_peer_id = self.id AND NOT r.internal
  AND r.status IN ('pending', 'accepted', 'declined', 'expired', 'escalated', 'fulfilled')
  AND NOT EXISTS (SELECT 1 FROM fl_sessions s WHERE s.id = r.id)
ORDER BY r.created_at
LIMIT 50;

-- name: FLAcceptedPeers :many
SELECT p.id, p.node_id, p.name FROM run_responses rr JOIN peers p ON p.id = rr.peer_id
WHERE rr.run_id = $1 AND rr.decision IN ('accepted', 'fulfilled') AND NOT p.is_self
ORDER BY rr.answered_at, p.node_id
LIMIT 100;

-- name: FLRunExists :one
SELECT EXISTS (SELECT 1 FROM workflow_runs WHERE id = $1);

-- name: InsertFLSession :exec
INSERT INTO fl_sessions (id, origin_peer_id, task, model_kind, protocol, hyperparams, rounds, current_round,
                         min_participants, round_timeout_s, round_deadline, retried, trainer_version, status,
                         failure_reason, created_at, updated_at)
VALUES (@id, sqlc.narg(origin_peer_id), @task, @model_kind, @protocol, @hyperparams, @rounds, @current_round,
        @min_participants, @round_timeout_s, sqlc.narg(round_deadline), @retried, @trainer_version, @status,
        sqlc.narg(failure_reason), @created_at, @created_at)
ON CONFLICT (id) DO NOTHING;

-- name: GetFLSession :one
SELECT s.*, r.title, cp.name AS coordinator, cp.node_id AS coordinator_node
FROM fl_sessions s
JOIN workflow_runs r ON r.id = s.id
JOIN peers cp ON cp.id = coalesce(s.origin_peer_id, (SELECT id FROM peers WHERE is_self))
WHERE s.id = $1;

-- name: LockFLSession :exec
SELECT 1 FROM fl_sessions WHERE id = $1 FOR UPDATE;

-- name: UpdateFLSession :execrows
UPDATE fl_sessions
SET current_round = @current_round, round_deadline = sqlc.narg(round_deadline), retried = @retried,
    trainer_version = @trainer_version, status = @status, failure_reason = sqlc.narg(failure_reason),
    local_round = @local_round, local_done = @local_done, comparison = @comparison,
    version = version + 1, updated_at = @updated_at
WHERE id = @id AND version = @version;

-- name: ListFLSessions :many
SELECT s.*, r.title, cp.name AS coordinator, cp.node_id AS coordinator_node
FROM fl_sessions s
JOIN workflow_runs r ON r.id = s.id
JOIN peers cp ON cp.id = coalesce(s.origin_peer_id, (SELECT id FROM peers WHERE is_self))
ORDER BY s.created_at DESC, s.id
LIMIT 200;

-- name: FLWorkSessions :many
SELECT s.*, r.title, cp.name AS coordinator, cp.node_id AS coordinator_node
FROM fl_sessions s
JOIN workflow_runs r ON r.id = s.id
JOIN peers cp ON cp.id = coalesce(s.origin_peer_id, (SELECT id FROM peers WHERE is_self))
WHERE s.status = 'training' OR (s.status = 'completed' AND NOT s.local_done)
ORDER BY s.created_at, s.id
LIMIT 50;

-- name: UpsertFLParticipant :exec
INSERT INTO fl_participants (session_id, peer_id, n_samples, last_round)
VALUES (@session_id, @peer_id, sqlc.narg(n_samples), @last_round)
ON CONFLICT (session_id, peer_id) DO UPDATE SET
    n_samples = coalesce(EXCLUDED.n_samples, fl_participants.n_samples),
    last_round = greatest(EXCLUDED.last_round, fl_participants.last_round);

-- name: ListFLParticipants :many
SELECT fp.session_id, fp.peer_id, fp.n_samples, fp.last_round, p.node_id, p.name, p.is_self
FROM fl_participants fp JOIN peers p ON p.id = fp.peer_id
WHERE fp.session_id = $1
ORDER BY p.is_self DESC, p.name
LIMIT 100;

-- name: InsertFLModel :exec
INSERT INTO fl_models (id, session_id, origin_peer_id, round, blob, metrics, is_final, created_at)
VALUES (@id, @session_id, sqlc.narg(origin_peer_id), @round, @blob, @metrics, @is_final, @created_at)
ON CONFLICT (session_id, round) DO NOTHING;

-- name: GetFLModelForRound :one
SELECT * FROM fl_models WHERE session_id = @session_id AND round = @round;

-- name: GetFLFinalModel :one
SELECT * FROM fl_models WHERE session_id = $1 AND is_final;

-- name: ListFLModelHistory :many
SELECT id, session_id, origin_peer_id, round, metrics, is_final, created_at
FROM fl_models WHERE session_id = $1
ORDER BY round
LIMIT 100;

-- name: InsertFLUpdate :execrows
INSERT INTO fl_updates (session_id, round, peer_id, blob, n_samples, metrics, received_at)
VALUES (@session_id, @round, @peer_id, @blob, @n_samples, @metrics, @received_at)
ON CONFLICT (session_id, round, peer_id) DO NOTHING;

-- name: ListFLUpdates :many
SELECT u.session_id, u.round, u.peer_id, u.blob, u.n_samples, u.metrics, u.received_at, p.node_id
FROM fl_updates u JOIN peers p ON p.id = u.peer_id
WHERE u.session_id = @session_id AND u.round = @round
ORDER BY p.node_id
LIMIT 100;

-- name: ClearFLUpdateBlobs :exec
UPDATE fl_updates SET blob = NULL WHERE session_id = @session_id AND round = @round;

-- name: InsertFLJob :exec
INSERT INTO fl_jobs (id, session_id, command, status, started_at)
VALUES (@id, sqlc.narg(session_id), @command, @status, @started_at);

-- name: FinishFLJob :exec
UPDATE fl_jobs
SET status = @status, exit_code = sqlc.narg(exit_code), log_tail = @log_tail, error = @error,
    finished_at = sqlc.narg(finished_at)
WHERE id = @id;

-- name: ListFLJobs :many
SELECT * FROM fl_jobs WHERE session_id = $1 ORDER BY started_at DESC LIMIT 100;

-- name: UpsertFLPrediction :exec
INSERT INTO fl_predictions (patient_id, task, model_id, session_id, score, computed_at)
VALUES (@patient_id, @task, @model_id, @session_id, @score, @computed_at)
ON CONFLICT (patient_id, task) DO UPDATE SET
    model_id = EXCLUDED.model_id, session_id = EXCLUDED.session_id, score = EXCLUDED.score,
    computed_at = EXCLUDED.computed_at;

-- name: ListFLPatientPredictions :many
SELECT pr.patient_id, pr.task, pr.model_id, pr.session_id, pr.score, pr.computed_at, s.model_kind, m.round, r.title
FROM fl_predictions pr
JOIN fl_sessions s ON s.id = pr.session_id
JOIN fl_models m ON m.id = pr.model_id
JOIN workflow_runs r ON r.id = pr.session_id
WHERE pr.patient_id = $1
ORDER BY pr.task
LIMIT 20;

-- name: TruncateFederated :exec
TRUNCATE fl_samples, fl_capabilities, fl_sessions CASCADE;
