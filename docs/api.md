# Node API

The HTTP API that `web` calls on its own hospital's node. It replaces the
mock layer in `web/src/api/` function by function: each endpoint below names
the front-end function it backs, so the web app can switch one module at a
time.

Schema: `backend/db/migrations/00001…00008` (goose). Product rules:
`saga-docs` PRD and data model v3.

## Conventions

- **Base path** `/api/v1`, served by the node (`node` binary). `web` reaches it
  through the same origin (nginx proxies `/api/`).
- **JSON** in camelCase, with the shapes of `web/src/mocks/types.ts`
  (`Patient`, `Resource`, `Workflow`, `NetworkRequest`, …). The API is the
  contract; when a shape must change, change `types.ts` in the same PR.
- **Ids** are UUID v7 strings made by the node. Departments keep their slug id
  (`cardiology`).
- **Auth**: `POST /auth/sign-in` sets an HTTP-only session cookie. Every other
  endpoint needs it. Patient-record endpoints also need a session that passed
  the second factor (`403 second_factor_required` otherwise).
- **Permissions**: every patient, record, prescription, resource and workflow operation needs a grant
  `{action, objectType, scope}` of the caller's role (`backend/internal/node/api/permissions.go` maps each
  operation). Scope `department` covers the caller's own department, `hospital` every department of this node,
  `network` also actions that reach other hospitals (sharing, loans, launching or answering workflows). A missing
  grant is `403 forbidden` and an audited `deny`. Staff, departments, roles and node settings stay admin-only.
- **Errors**: `{"error": "not_found", "message": "Patient was not found on this node"}`
  with 400 `invalid`, 401 `unauthenticated`, 403 `forbidden` /
  `second_factor_required`, 404 `not_found`, 409 `conflict` (stale `version`),
  422 `validation` (with `fields`).
- **Writes**: every change writes its business rows, an `audit_events` row and,
  when other hospitals must know, an `outbox` row, in one transaction.
- **Concurrency**: mutable rows carry `version`; `PATCH`/`PUT` may send
  `If-Match: <version>` and get 409 on mismatch.
- **Lists**: `page`, `pageSize` (default 10, max 100) where paginated.

## Modules

Each module is one Go package under `backend/internal/node/api/<module>`, with
its sqlc queries in `backend/internal/database/queries/<module>.sql`.

| # | Module | Tables | Front-end file |
|---|---|---|---|
| 1 | platform | `peers`, `node_settings`, `outbox`, `inbox`, `audit_events` | `api/network.ts`, `api/settings.ts` (node part), `api/insights.ts` (audit) |
| 2 | identity | `departments`, `roles`, `staff`, `credentials`, `second_factors`, `sessions`, `invites`, `preferences` | `api/auth.ts`, `api/settings.ts` (me, staff) |
| 3 | patients | `patients`, `patient_columns` | `api/patients.ts` (list, get, create, import, update, columns) |
| 4 | records | `record_versions`, `record_events`, `comments`, `vitals`, `medications`, `files`, `shares`, `access_requests` | `api/patients.ts` (saveRecord, addComment, shareRecord) |
| 5 | resources | `resources`, `loans` | `api/resources.ts` |
| 6 | workflows | `workflows`, `workflow_runs`, `run_responses` | `api/workflows.ts` |
| 7 | notifications | `notifications` | `api/insights.ts` (notifications) |
| 8 | assistant | `assistant_threads`, `assistant_messages` | `api/assistant.ts` |
| 9 | search | none (queries over 3–6) | `api/search.ts` |
| 10 | analytics | none (queries over 3–6) | `api/insights.ts` (getAnalytics) |
| 11 | surveillance | `surveillance_alerts` (counts over `patients`) | `features/surveillance` |

## Endpoints

### 1. Platform

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/healthz` | — | Exists |
| GET | `/api/v1/hospitals` | `listHospitals` | `Hospital[]`; self has `status: "local"`. With `offlineMode` every other peer is `offline` |
| GET | `/api/v1/hospitals/{id}` | `getHospital` | `Hospital` |
| GET | `/api/v1/settings` | `getSettings` | `node_settings` + current user's `preferences` merged into the `Settings` shape |
| PATCH | `/api/v1/settings` | `updateSettings` | Node fields admin-only; notification fields go to `preferences` |
| GET | `/api/v1/audit` | `listAudit` | `AuditEntry[]`, newest first, paginated; admin-only |
| GET | `/api/v1/audit/verify` | — | Walks the hash chain; returns `{valid, brokenAt}` |
| GET | `/api/v1/events` | replaces `saga:sync` | Server-sent events: `notification`, `request`, `patient`, `resource`, `sync`. The web app invalidates queries on each |
| POST | `/api/v1/dev/reset` | `resetDemoData` | Only when `SAGA_DEMO=1`: truncate and reseed |
| POST | `/api/v1/dev/ping` | `pingPeer` | Only when `DEV_ENDPOINTS=true`; admins: emit a `ping` event to a peer through the outbox, 202 `{eventId, subjects}` |

### 2. Identity

| Method | Path | Front-end | Notes |
|---|---|---|---|
| POST | `/api/v1/auth/sign-in` | `signIn` | `{email, password}` → `CurrentUser`; sets cookie |
| POST | `/api/v1/auth/sign-out` | `signOut` | Revokes the session |
| POST | `/api/v1/auth/second-factor` | — | WebAuthn assertion or TOTP code; marks the session |
| POST | `/api/v1/auth/join` | `joinNode` | `{code, name, departmentId, password}` (password ≥ 12) → creates staff from the invite, signs in |
| POST | `/api/v1/auth/join/security-key` | — | Enrols the first security key after join |
| GET | `/api/v1/me` | `getMe` | `CurrentUser` |
| PATCH | `/api/v1/me` | `updateMe` | `name`, `title`, `email`, `phone`, `locale` |
| PUT | `/api/v1/me/password` | — | `{current, next}` |
| GET | `/api/v1/me/sessions` | — | Active sessions; `DELETE /api/v1/me/sessions/{id}` revokes |
| GET | `/api/v1/setup` | onboarding | `{needed}`: true while the node has no staff; public |
| POST | `/api/v1/setup` | onboarding | `{hospital, admin, departments[]}` → `CurrentUser` + session cookie; creates the default roles; public, 409 once any staff exists |
| GET | `/api/v1/departments` | replaces seed `departments` | `Department[]` |
| POST | `/api/v1/departments` | onboarding, settings | `{id (slug), name, head, beds, floor}` → `Department`; admin-only, 409 on a taken id |
| PATCH | `/api/v1/departments/{dept}` | onboarding, settings | `name`, `head`, `beds`, `floor`, `closed`, `closedReason` (required to close); admin-only. A closed department refuses new patients (422 on `departmentId`); reads, records and resources keep working |
| DELETE | `/api/v1/departments/{dept}` | onboarding, settings | admin-only; 409 while staff, invites, patients or resources use it |
| GET | `/api/v1/roles` | replaces `ROLES` constant | `{id, name, permissions[]}[]` (configurable roles, D-23) |
| POST | `/api/v1/roles` | onboarding, settings | `{name, permissions: {action, objectType, scope}[]}` → `Role`; admin-only |
| PATCH | `/api/v1/roles/{id}` | onboarding, settings | `name`, `permissions`; admin-only |
| DELETE | `/api/v1/roles/{id}` | onboarding, settings | admin-only; 409 while staff or invites hold it |
| GET | `/api/v1/staff` | `listStaff` | `Staff[]` |
| POST | `/api/v1/staff/invites` | `inviteStaff` | `{name, email, role, departmentId, admin?}` → `Staff` (pending) + invite code; admin-only |
| PATCH | `/api/v1/staff/{id}` | `updateStaff` | `role`, `departmentId`, `admin`; admin-only |
| DELETE | `/api/v1/staff/{id}` | `removeStaff` | Soft delete (`removed_at`), revokes sessions; admin-only |

### 3. Patients

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/departments/{dept}/patients` | `listPatients` | Query: `tab`, `q`, `ward`, `attending`, `page`, `pageSize`, `sort`, `dir` → `PatientPage` (`rows`, `total`, `counts`, `wards`, `attendings`) |
| POST | `/api/v1/patients` | `createPatient` | `NewPatient` → `Patient`; new MRN; first record version "Admission note"; 422 if a required column is empty |
| POST | `/api/v1/patients/import` | `importPatients` | `NewPatient[]` in one transaction; 422 lists bad rows, nothing is saved |
| GET | `/api/v1/patients/{id}` | `getPatient` | Full `Patient`: vitals, medications, live `recordHtml`, `events`, `comments` (with replies), `versions`, `sharedWith` |
| PATCH | `/api/v1/patients/{id}` | `updatePatient` | `PatientPatch` (`custom` merged). `departmentId` + `ward` move the patient to another open department; needs the permission in both, clears the bed unless sent |
| GET | `/api/v1/departments/{dept}/columns` | `getColumns` | `Column[]` ordered by `position` |
| POST | `/api/v1/departments/{dept}/columns` | `addColumn` | `{label, type, required, shared, format, options}` → `Column` |
| PATCH | `/api/v1/departments/{dept}/columns/{key}` | `updateColumn` | `visible`, `label`, `required`, `shared`, `position` |
| DELETE | `/api/v1/departments/{dept}/columns/{key}` | `removeColumn` | 400 on built-in columns |
| GET | `/api/v1/departments/{dept}/patients.csv` | export | CSV of the current filter |

### 4. Records

| Method | Path | Front-end | Notes |
|---|---|---|---|
| PUT | `/api/v1/patients/{id}/record` | `saveRecord` | `{html}` → `{savedAt, version}`; new `record_versions` row; 409 if the live version is signed or a newer version exists |
| POST | `/api/v1/patients/{id}/record/sign` | "Sign entry" | Locks the live version |
| POST | `/api/v1/patients/{id}/record/versions/{versionId}/restore` | "Restore" | Copies an old version into a new live one |
| POST | `/api/v1/patients/{id}/comments` | `addComment` | `{body, section, parentId?}`; `@name` → `mentions` + notification |
| PATCH | `/api/v1/patients/{id}/comments/{commentId}` | — | `{resolved}` |
| POST | `/api/v1/patients/{id}/vitals` | — | `{label, value, unit, range, state}` |
| POST | `/api/v1/patients/{id}/medications` | — | `Medication`; dose change = new row + activity item |
| GET | `/api/v1/patients/{id}/files` | Files tab | `{id, name, mime, size, uploadedAt}[]` |
| POST | `/api/v1/patients/{id}/files` | "Attach a file" | multipart |
| GET | `/api/v1/files/{id}` | — | Download; audited as a read |
| POST | `/api/v1/patients/{id}/shares` | `shareRecord` | `{hospitalId, purpose, expiresAt}` (D-24; default 7 days) → `Patient`; outbox `share.granted` |
| DELETE | `/api/v1/patients/{id}/shares/{shareId}` | — | Revoke; outbox `share.revoked` |
| POST | `/api/v1/access-requests` | ⌘K "Request access" | `{hospitalId, patientRef, reason}` → `202` with `queued` when the peer is offline, else `pending`; writes an `access_requests` row, an `access.requested` outbox row and an audit row |

### 5. Resources

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/departments/{dept}/resources` | `listResources` | `ResourceSummary` (`items` with computed `level`/`levelLabel`, `kpis`) |
| POST | `/api/v1/resources` | `createResource` | `NewResource`; `shared` defaults to `node_settings.share_by_default` |
| PATCH | `/api/v1/resources/{id}` | `updateResource` | `status`, `quantity`, `location`, `sub`; `quantity < threshold` → `low` |
| PUT | `/api/v1/resources/{id}/shared` | `setShared` | `{shared}`; outbox `resource.shared_changed` (peers' capacity) |
| POST | `/api/v1/resources/{id}/loans` | — | `{hospitalId, quantity, dueAt, runId?}`; status `on-loan` |
| POST | `/api/v1/loans/{id}/return` | — | Closes the loan |

### 6. Workflows

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/workflows` | `listWorkflows` | Own and published by peers |
| GET | `/api/v1/workflows/{id}` | `getWorkflow` | |
| POST | `/api/v1/workflows` | `createWorkflowDraft` | Next `WF-###` code, default canvas |
| PUT | `/api/v1/workflows/{id}` | `saveWorkflow(w, false)` | Own workflows only |
| POST | `/api/v1/workflows/{id}/publish` | `saveWorkflow(w, true)` | `status: active`, `publishedVersion + 1`; outbox `workflow.published` to its targets (all when none) |
| PATCH | `/api/v1/workflows/{id}/status` | `setWorkflowStatus` | `active` / `archived`; `active` needs a published version; outbox `workflow.published` so peers see the change |
| POST | `/api/v1/workflows/{id}/runs` | `executeWorkflow` | `{values, targets?}` → `NetworkRequest`; validates values against the fields; `due_at` = now + `response_minutes`; outbox `run.created` to targets, which waits in the outbox while a target is offline |
| GET | `/api/v1/requests` | `listRequests` | `NetworkRequest[]`; `direction` from `from_peer_id` |
| POST | `/api/v1/requests/{id}/respond` | `respondToRequest` | Incoming, pending runs only. `{status: accepted|declined, note}`; `note` required to decline; outbox `run.responded` to the requester |
| POST | `/api/v1/requests/{id}/fulfil` | — | Requester marks an accepted run `fulfilled`; outbox `run.fulfilled` to the hospitals that accepted |

Rules of a run (`backend/internal/node/workflow`):

- **Executors**: launching and answering need one of the workflow's roles (`Any doctor` covers physicians and residents) or a network administrator; else 403.
- **Nearest first**: with more targets than `maxResponders`, the nearest `maxResponders` are asked; each decline asks the next one (`run.created` to it). Without nearest first every target is asked at once.
- **First N to accept**: once `maxResponders` hospitals accepted, or the run is fulfilled, nobody else is asked and the asked hospitals that have not answered get `run.cancelled` (status `cancelled`).
- **Scope**: `external` asks other hospitals, `internal` asks this hospital's executors (the run stays on this node; an executor answers it from Incoming), `both` does the two.
- **Steps** (`actions`): each runs `on` `launch` / `fulfil` (launching hospital) or `accept` (where accepted), through the domain services (resources, patients, notifications) or, for `row`, a checked update of one column of a row this node owns in an open business table (`store.stepTables`; identity, sessions, roles, audit, messaging, sharing, signed versions and workflows are closed). Steps run in the transaction of the launch, answer or fulfil (`store.InTx` joins it): one failing step saves nothing. A workflow of another hospital may only run `resource` and `notify` steps here; the others are skipped and logged.
- **Log**: `GET /api/v1/requests/{id}/log` lists everything the run did on this node (`run_events`): launched, sent, delivered (`run.received` receipt), received, answers, asked next, not needed, escalated or expired, fulfilled, each step. The Workflows page opens it with **Log** on any run.
- **Deadline**: every 30 s the node closes runs past `due_at`. Runs of an escalating workflow become `escalated` on the requester (alert to the whole hospital, naming `escalateTo`) and on each target (alert: still waiting for your answer; it can still answer). The rest become `expired`; the launcher is notified. No coordinator node exists yet (PRD A-09), so escalation stays within each hospital.

Only own workflows (`own: true`) can be saved, published or archived (403 otherwise). A peer's published workflow is stored read-only with its sender as origin and can be launched to any peer. Code: `backend/internal/node/workflow`.

### 7. Notifications

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/notifications` | `listNotifications` | Current user's and node-wide |
| POST | `/api/v1/notifications/read` | `markNotificationsRead` | `{ids?}`; no ids = all |

### 8. Assistant

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/assistant/threads` | `listThreads` | Current user's |
| GET | `/api/v1/assistant/threads/{id}` | `getThread` | |
| POST | `/api/v1/assistant/ask` | `ask` | `{question, threadId?, patientId?, dept}` → `AssistantThread`. Answers from node data only, through the agent's retrieval tools (fixed sqlc queries); answers may carry `components` (HTML shown in a sandboxed iframe); audit when patients are cited |
| PATCH | `/api/v1/assistant/threads/{id}` | `renameThread` | `{title}` |
| DELETE | `/api/v1/assistant/threads/{id}` | `deleteThread` | |

### 9. Search

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/search` | `search` | `q` (2 characters or more, else `[]`), `dept` → `SearchHit[]`: patients (name, MRN, CNAS; at most 4, current department first), records (2), network copies and hospitals (3), resources (3), workflows (3). One `searched` audit row per query that found patients |

### 10. Analytics

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/departments/{dept}/analytics` | `getAnalytics` | `period=week|month|year` (default `month`; windows of 7, 30 and 365 days against the window before) → `Analytics`; `422` on another period |
| GET | `/api/v1/departments/{dept}/analytics.csv` | "Export report" | Same data, one section per widget; `Content-Disposition: attachment; filename=saga-<dept>-analytics-<period>.csv` |

### 11. Surveillance

Outbreak surveillance (FR-PUB-001): each node counts its own admissions per
syndrome and alerts on a clear rise. Design: [outbreak-surveillance.md](outbreak-surveillance.md).

| Method | Path | Front-end | Notes |
|---|---|---|---|
| GET | `/api/v1/surveillance/alerts` | `useAlerts` | `state=live|all` → `SurveillanceAlert[]`, live first, at most 100 |
| PATCH | `/api/v1/surveillance/alerts/{id}` | `useSetAlertStatus` | `{status: acknowledged|dismissed}`, `If-Match`; only the home hospital's alerts (400 for a replica) |
| GET | `/api/v1/surveillance/signals` | `useSignals` | `SurveillanceSignal[]`: 21 windows of 24 h per syndrome with the expected band |
| POST | `/api/v1/surveillance/scan` | `useScanSurveillance` | Runs the detector now (it also runs every `SURVEILLANCE_INTERVAL`) → `SurveillanceScan` |

## Between hospitals (outbox events)

Published by the relay to NATS (`nats-architecture.md`), applied through the
inbox. `data` is what the receiving node stores as its own, with `origin_peer_id`
set to the sender (no replicas: [ADR-005](adr/005-no-replicas-targeted-sends.md)).

| Type | When | Receivers |
|---|---|---|
| `peer.capacity_changed` | Shared resources change | All |
| `resource.shared_changed` | Resource shared or unshared | All |
| `workflow.published` | Workflow published or archived | All, or its targets |
| `run.created` | Workflow launched | Targets |
| `run.responded` | Target accepts or declines | Requester |
| `run.fulfilled`, `run.cancelled` | Requester fulfilled the run, or no more answers are needed | Hospitals that accepted / asked hospitals that have not answered |
| `share.granted`, `share.revoked` | Record share | That peer |
| `record.version_committed` | New record version of a shared patient | Peers with an active share |
| `access.requested`, `access.answered` | ⌘K request access | Holder / requester |
| `surveillance.alert_changed` | Outbreak alert raised, updated, acknowledged, resolved or dismissed (**not sent yet**: no messaging between hospitals) | All |

## Build order

1. identity (sign-in, me, departments, roles, staff), platform (hospitals, settings, audit, SSE).
2. patients and records.
3. resources.
4. workflows and notifications, then the outbox relay and inbox consumer.
5. search, analytics, assistant.

For each module: sqlc queries → handlers → swap the matching `web/src/api/*.ts`
functions from `db` to `fetch`. Keep the mocks behind `VITE_MOCK=1` until all
modules are wired.
