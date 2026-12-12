-- name: ListWorkflows :many
SELECT w.*, coalesce(w.origin_peer_id, self.id)::uuid AS hospital_id,
       (SELECT count(*) FROM workflow_runs r WHERE r.workflow_id = w.id)::int AS runs
FROM workflows w, (SELECT id FROM peers WHERE is_self) self
WHERE w.origin_peer_id IS NULL OR w.status <> 'draft'
ORDER BY w.updated_at DESC, w.id
LIMIT 500;

-- name: GetWorkflow :one
SELECT w.*, coalesce(w.origin_peer_id, self.id)::uuid AS hospital_id,
       (SELECT count(*) FROM workflow_runs r WHERE r.workflow_id = w.id)::int AS runs
FROM workflows w, (SELECT id FROM peers WHERE is_self) self
WHERE w.id = $1;

-- name: LockWorkflow :exec
SELECT 1 FROM workflows WHERE id = $1 FOR UPDATE;

-- name: NextWorkflowNumber :one
SELECT (coalesce(max(substring(code FROM 4)::int), 0) + 1)::int
FROM workflows
WHERE origin_peer_id IS NULL AND code ~ '^WF-[0-9]+$';

-- name: InsertWorkflow :exec
INSERT INTO workflows (id, origin_peer_id, code, title, description, danger, resource, resource_type, targets,
                       nearest_first, max_responders, roles, fields, response_minutes, escalate, escalate_to,
                       notify_sms, banner, nodes, status, published_version, defined_by, published_at, version,
                       scope, actions, created_at, updated_at)
VALUES (@id, sqlc.narg(origin_peer_id), @code, @title, @description, @danger, @resource, @resource_type,
        sqlc.narg(targets)::uuid[], @nearest_first, @max_responders, @roles, @fields, @response_minutes, @escalate,
        @escalate_to, @notify_sms, @banner, @nodes, @status, @published_version, @defined_by,
        sqlc.narg(published_at), 1, @scope, @actions, @updated_at, @updated_at);

-- name: UpdateWorkflow :execrows
UPDATE workflows
SET title = @title, description = @description, danger = @danger, resource = @resource,
    resource_type = @resource_type, targets = sqlc.narg(targets)::uuid[], nearest_first = @nearest_first,
    max_responders = @max_responders, roles = @roles, fields = @fields, response_minutes = @response_minutes,
    escalate = @escalate, escalate_to = @escalate_to, notify_sms = @notify_sms, banner = @banner, nodes = @nodes,
    status = @status, published_version = @published_version, defined_by = @defined_by,
    published_at = sqlc.narg(published_at), scope = @scope, actions = @actions, version = version + 1,
    updated_at = @updated_at
WHERE id = @id AND version = @version AND origin_peer_id IS NULL;

-- name: UpsertPeerWorkflow :execrows
-- A definition another hospital published. Never overwrites an own row, and an
-- older published version never replaces a newer one.
INSERT INTO workflows (id, origin_peer_id, code, title, description, danger, resource, resource_type, targets,
                       nearest_first, max_responders, roles, fields, response_minutes, escalate, escalate_to,
                       notify_sms, banner, nodes, status, published_version, defined_by, published_at, version,
                       scope, actions, created_at, updated_at)
VALUES (@id, @origin_peer_id, @code, @title, @description, @danger, @resource, @resource_type,
        sqlc.narg(targets)::uuid[], @nearest_first, @max_responders, @roles, @fields, @response_minutes, @escalate,
        @escalate_to, @notify_sms, @banner, @nodes, @status, @published_version, @defined_by,
        sqlc.narg(published_at), 1, @scope, @actions, @updated_at, @updated_at)
ON CONFLICT (id) DO UPDATE SET
    code = EXCLUDED.code, title = EXCLUDED.title, description = EXCLUDED.description, danger = EXCLUDED.danger,
    resource = EXCLUDED.resource, resource_type = EXCLUDED.resource_type, targets = EXCLUDED.targets,
    nearest_first = EXCLUDED.nearest_first, max_responders = EXCLUDED.max_responders, roles = EXCLUDED.roles,
    fields = EXCLUDED.fields, response_minutes = EXCLUDED.response_minutes, escalate = EXCLUDED.escalate,
    escalate_to = EXCLUDED.escalate_to, notify_sms = EXCLUDED.notify_sms, banner = EXCLUDED.banner,
    nodes = EXCLUDED.nodes, status = EXCLUDED.status, published_version = EXCLUDED.published_version,
    defined_by = EXCLUDED.defined_by, published_at = EXCLUDED.published_at, scope = EXCLUDED.scope,
    actions = EXCLUDED.actions, version = workflows.version + 1,
    updated_at = EXCLUDED.updated_at
WHERE workflows.origin_peer_id IS NOT NULL AND workflows.published_version <= EXCLUDED.published_version;

-- name: ListActivePeers :many
SELECT id, node_id, name, lat, lng FROM peers WHERE NOT is_self AND removed_at IS NULL ORDER BY name, node_id LIMIT 500;

-- name: PeersByNodes :many
SELECT id, node_id, is_self, name, lat, lng FROM peers WHERE node_id = ANY(@node_ids::text[]);

-- name: PeersByIDs :many
SELECT id, node_id, is_self, name, lat, lng FROM peers WHERE id = ANY(@ids::uuid[]) AND removed_at IS NULL;

-- name: InsertRun :exec
INSERT INTO workflow_runs (id, workflow_id, workflow_version, from_peer_id, to_peer_ids, waiting_peer_ids, internal,
                           launched_by, title, detail, danger, "values", status, due_at, created_at, updated_at)
VALUES (@id, @workflow_id, @workflow_version, @from_peer_id, @to_peer_ids, @waiting_peer_ids, @internal,
        sqlc.narg(launched_by), @title, @detail, @danger, @values, @status, @due_at, @created_at, @created_at)
ON CONFLICT (id) DO NOTHING;

-- name: ListRuns :many
SELECT r.id, r.workflow_id, r.from_peer_id, r.to_peer_ids, r.title, r.detail, r.danger, r."values", r.status,
       r.due_at, r.created_at, r.internal, (r.from_peer_id = self.id)::bool AS outgoing,
       coalesce(a.responder, '')::text AS responder, coalesce(a.answered_at, r.created_at)::timestamptz AS answered_at, coalesce(a.reason, '')::text AS reason
FROM workflow_runs r
CROSS JOIN (SELECT id FROM peers WHERE is_self) self
LEFT JOIN LATERAL (
    SELECT responder, answered_at, reason FROM run_responses
    WHERE run_id = r.id
    ORDER BY (decision IN ('accepted', 'fulfilled')) DESC, answered_at DESC
    LIMIT 1
) a ON true
WHERE r.from_peer_id = self.id OR self.id = ANY(r.to_peer_ids)
ORDER BY r.created_at DESC, r.id
LIMIT 500;

-- name: GetRunForUpdate :one
SELECT r.*, (r.from_peer_id = (SELECT id FROM peers WHERE is_self))::bool AS outgoing
FROM workflow_runs r WHERE r.id = $1 FOR UPDATE;

-- name: SetRunStatus :exec
UPDATE workflow_runs SET status = @status, updated_at = @updated_at WHERE id = @id;

-- name: UpsertRunResponse :exec
INSERT INTO run_responses (run_id, peer_id, decision, reason, responder, answered_at)
VALUES (@run_id, @peer_id, @decision, sqlc.narg(reason), @responder, @answered_at)
ON CONFLICT (run_id, peer_id) DO UPDATE SET
    decision = EXCLUDED.decision, reason = EXCLUDED.reason, responder = EXCLUDED.responder,
    answered_at = EXCLUDED.answered_at;

-- name: RunResponseCounts :one
SELECT (count(*) FILTER (WHERE decision IN ('accepted', 'fulfilled')))::int AS accepted,
       (count(*) FILTER (WHERE decision = 'declined'))::int AS declined
FROM run_responses WHERE run_id = $1;

-- name: AcceptedPeers :many
SELECT p.node_id FROM run_responses rr JOIN peers p ON p.id = rr.peer_id
WHERE rr.run_id = $1 AND rr.decision = 'accepted' AND NOT p.is_self
LIMIT 100;

-- name: MarkResponseFulfilled :exec
UPDATE run_responses SET decision = 'fulfilled'
WHERE run_id = @run_id AND peer_id = @peer_id AND decision = 'accepted';

-- name: CloseOverdueRuns :many
-- Runs past their deadline: runs of an escalating workflow become escalated
-- (on the requester and on every target, which can still answer), the rest
-- expired. Bounded per call; the caller loops.
WITH due AS (
    SELECT r.id FROM workflow_runs r
    WHERE r.status IN ('queued', 'pending') AND r.due_at <= @now::timestamptz
    ORDER BY r.due_at
    LIMIT 200
    FOR UPDATE SKIP LOCKED
)
UPDATE workflow_runs r
SET status = CASE WHEN w.escalate THEN 'escalated' ELSE 'expired' END,
    escalated_at = CASE WHEN w.escalate THEN @now::timestamptz END,
    updated_at = @now::timestamptz
FROM due, workflows w, (SELECT id FROM peers WHERE is_self) self
WHERE r.id = due.id AND w.id = r.workflow_id
RETURNING r.id, r.title, r.status, r.launched_by, (r.from_peer_id = self.id)::bool AS outgoing, w.escalate_to;

-- name: TruncateWorkflows :exec
TRUNCATE run_responses, workflow_runs, workflows CASCADE;

-- name: AskNextPeer :one
-- Moves the first waiting hospital of a nearest-first run to the asked ones.
UPDATE workflow_runs
SET to_peer_ids = to_peer_ids || waiting_peer_ids[1:1], waiting_peer_ids = waiting_peer_ids[2:], updated_at = @updated_at
WHERE id = @id AND cardinality(waiting_peer_ids) > 0
RETURNING to_peer_ids[cardinality(to_peer_ids)]::uuid AS asked;

-- name: ClearWaitingPeers :exec
UPDATE workflow_runs SET waiting_peer_ids = '{}' WHERE id = $1;

-- name: UnansweredPeers :many
-- Asked hospitals that have not answered a run yet.
SELECT p.node_id FROM workflow_runs r JOIN peers p ON p.id = ANY(r.to_peer_ids)
WHERE r.id = $1 AND NOT p.is_self
  AND NOT EXISTS (SELECT 1 FROM run_responses rr WHERE rr.run_id = r.id AND rr.peer_id = p.id)
LIMIT 100;

-- name: ExecutorOf :one
SELECT ro.name AS role, s.network_admin, (d.closed_at IS NOT NULL)::boolean AS department_closed
FROM staff s JOIN roles ro ON ro.id = s.role_id LEFT JOIN departments d ON d.id = s.department_id WHERE s.id = $1;

-- name: InsertRunEvent :exec
INSERT INTO run_events (id, run_id, at, kind, hospital, actor, message)
VALUES (@id, @run_id, @at, @kind, @hospital, @actor, @message);

-- name: ListRunEvents :many
SELECT id, run_id, at, kind, hospital, actor, message FROM run_events WHERE run_id = $1 ORDER BY at, id LIMIT 500;

-- name: RunVisible :one
SELECT EXISTS (SELECT 1 FROM workflow_runs WHERE id = $1);

-- name: LocalResourceByCode :one
SELECT id, quantity FROM resources WHERE origin_peer_id IS NULL AND code = $1;

-- name: LocalPatientByMRN :one
SELECT id FROM patients WHERE origin_peer_id IS NULL AND mrn = $1;

-- name: StaffIDsByRole :many
SELECT s.id FROM staff s JOIN roles ro ON ro.id = s.role_id WHERE ro.name = $1 ORDER BY s.id LIMIT 200;

-- name: ColumnType :one
-- Type of a column of a public table, for the generic row action.
SELECT udt_name::text FROM information_schema.columns
WHERE table_schema = 'public' AND table_name = @table_name::text AND column_name = @column_name::text;

-- name: RunResponseOf :one
SELECT decision FROM run_responses WHERE run_id = @run_id AND peer_id = @peer_id;
