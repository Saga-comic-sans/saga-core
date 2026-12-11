# Federated learning between hospitals (design)

> **Status: Planned. Nothing in this document is built yet.** It records the design agreed in a working session
> on 2026-12-11. It is the brief for the Claude Code sessions that will implement the feature. Update the
> [implementation status](#16-implementation-status) table as phases land.

## 0. How to use this document (for Claude sessions)

- This document is the **single source of context** for the federated learning (FL) feature. Read it fully
  before working on any FL task, then read the repo rules: [AGENTS.md](../AGENTS.md), the guides of the area
  you touch ([guides/README.md](../guides/README.md)), and [architecture.md](architecture.md).
- The repo rules win over this document. If this document and a rule disagree, **stop and ask the owner**.
- Several steps need the **owner's approval first** (section 3.2). Don't add Python, a new Docker image or a
  new third-party image until the approval is recorded in section 16.
- Work **one phase at a time** (section 14). Each phase has its own scope and acceptance criteria. Don't build
  ahead.
- Contracts in section 8 are the agreement between the people working in parallel. Change a contract here
  first, then in code.
- Never commit or push unless the user asks. `make check` must pass before you report a phase done.

---

## 1. Summary

Hospitals in the SAGA network can **train a machine learning model together without sharing patient data**.
One hospital starts a training run as a **workflow**: it picks a model and a task, and the network shows only
the hospitals that **can** take part (they run the needed model and hold the needed data). Those hospitals
are invited and **accept or refuse** (refusal needs a reason), like any SAGA request. Accepted hospitals train
on their own data, on CPU, inside their own node. Only model parameters travel. The hospital that started the
run averages or merges them into the global model, and every participant receives the final model to make
predictions on its own patients.

Hackathon scope: a proof of concept with **two model kinds** on **one prediction task**:

| Model kind | Library | Federated protocol |
|---|---|---|
| Small neural network (MLP) | scikit-learn `MLPClassifier` | **FedAvg**, several rounds |
| Random forest | scikit-learn `DecisionTreeClassifier` (trees built per hospital) | **Ensemble merge**, one round |

Training runs in a **Python trainer container** that the Go node starts for each job, then removes. No torch,
no GPU, small synthetic datasets.

Known loopholes are accepted for the hackathon and listed in section 12.

---

## 2. Decisions taken

| # | Decision | Why |
|---|---|---|
| FL-D1 | FL is launched **as a workflow-style request**: one hospital initiates, the targets accept or refuse with a reason | Same mental model as every SAGA exchange (D-03, D-12); the accept/refuse flow already exists in the product |
| FL-D2 | **Capability-based targeting**: each hospital publishes which tasks and model kinds it can train, its trainer version and its sample count. The launch dialog only lists hospitals that qualify | Not all hospitals have the same models or data |
| FL-D3 | **No central server.** The hospital that launches a session is the **coordinator of that session only** and alone writes the global model versions. Participants send updates to it. Any hospital can launch its own session | Brief: no central authority. Mirrors single-writer ownership (D-19): the session's home hospital owns its model like a record's home hospital owns the record |
| FL-D4 | The coordinator also **trains on its own data** (it is a participant too) | It has data; it should benefit |
| FL-D5 | **Python trainer in its own Docker image**, started per job by the Go node, then removed. The team chose this over a subprocess in the node image or a sidecar, **for isolation during development** | Keeps Python and its dependencies off the Go image and off developers' machines; one clean image |
| FL-D6 | The Go node starts the trainer through the **Docker Engine HTTP API**, using Go's standard `net/http`, behind a **socket proxy** limited to container operations | No new Go module (AGENTS.md rule 5); limits what the node can ask Docker to do |
| FL-D7 | The trainer has **no network and no database access**. Go extracts the rows, writes them to the job folder, and reads back the result | Privacy argument: the trainer only sees what Go gives it. Python stays stateless |
| FL-D8 | Python owns the model logic through **five commands**: `info`, `train`, `aggregate`, `evaluate`, `predict`. Go treats model parameters as an **opaque JSON blob** (with a size limit) | Go stays model-agnostic; a new model kind is a new Python module |
| FL-D9 | **No pickle anywhere.** Models are serialised as plain JSON arrays (MLP weights, tree node arrays) and rebuilt by our own code | Unpickling a model received from another hospital means running its code (remote code execution) |
| FL-D10 | **Neural network: FedAvg** (average of weights, weighted by sample count) over N rounds | Standard, simple, works with scikit-learn's MLP |
| FL-D11 | **Random forest: one-shot ensemble merge.** Each hospital trains K trees; the coordinator concatenates them into one forest. **Trees are never averaged** | Trees can't be averaged; federated gradient boosting needs many round trips and is out of scope |
| FL-D12 | **Fixed feature scaling** defined by the task (known clinical ranges), not learned per hospital | Per-hospital standardisation would give each hospital different inputs for the same weights |
| FL-D13 | **Batch predictions**: after a session completes, each participant scores its patients once and stores the scores. The UI reads the table; no Python call per page view | Starting Python and importing scikit-learn takes about 0.5–1 s |
| FL-D14 | A **separate synthetic training dataset per hospital**, different by design (non-IID) and with overlapping values; the clinical demo data stays as it is | The current seed gives every hospital the same patients and perfectly separable vitals (section 4.3), which proves nothing |
| FL-D15 | One task for both models in the hackathon: **`critical_risk`**: will this patient become critical in the next 24 h? | One dataset, two protocols, and the two models can be compared in the demo |
| FL-D16 | FL sessions have **their own invitation flow and tables** (independent of the unbuilt workflow backend); integration into the Workflows screens comes later | The workflow backend returns 501 today (section 4.2); FL must not wait for it |
| FL-D17 | Messages between hospitals go through an **`fl.Transport` interface**: outbox/inbox when it exists, a temporary NATS shortcut until then (section 8.4) | Messaging between hospitals is not built yet (section 4.2) |

### 2.1 Alternatives considered and rejected

| Alternative | Why not |
|---|---|
| Pure Go models (logistic regression or MLP written by hand) | Viable and needs no Python, but the team wants tree models and scikit-learn; rejected by team choice |
| Python as a subprocess inside the node image | No Docker socket needed and simplest; the team preferred a separate image for isolation (FL-D5). **Fallback if the owner refuses socket access**: the trainer contract (section 8.1) doesn't change, only the runner |
| A Python sidecar container always running | One more always-on service per hospital, plus an API to secure |
| PyTorch or Flower | About 2 GB of dependencies; not needed for small CPU models |
| One central aggregator | Forbidden by the brief (no central authority) |
| Averaging trees, or federated XGBoost | Trees can't be averaged; histogram-based federated boosting needs one exchange per split |
| Mounting the raw Docker socket into the node | Equivalent to root on the host; use a socket proxy instead (FL-D6) |

---

## 3. Constraints

### 3.1 Repo rules that apply (from [AGENTS.md](../AGENTS.md))

1. Stay inside the phase's scope.
2. Read the guides of the area before editing.
3. HTTP contract first: edit `backend/api/openapi.yaml`, regenerate, then every consumer ([contracts](../guides/contracts.md)).
4. New web features come from `make new-feature NAME=federated`.
5. **The stack is fixed** ([principles](../guides/general/principles.md)): nothing new in `go.mod` or `web/package.json`
   without the owner. **Python is a new language: owner approval required.**
6. Local-first: single-writer ownership, outbox/inbox, never block on the hub or PD.
7. No real patient data anywhere; never read or write `.env` files (only `.env.example`).
8. Never edit committed migrations or generated files; never disable a check.
9. `make check` passes before reporting done.

### 3.2 Approvals needed before building

| Approval | From | Needed before |
|---|---|---|
| Python 3.12 + numpy + scipy + scikit-learn in a new `trainer/` area | Repo owner | Phase 1 |
| New image `saga/trainer` built by the repo | Repo owner | Phase 2 |
| Third-party image for the Docker socket proxy (e.g. `tecnativa/docker-socket-proxy`, pinned) and Docker socket access | Repo owner | Phase 2 |
| Product decision **D-27** revising non-goal NG-08, and a new requirement area `FED` in the PRD | Product team (PRD in `saga-docs`) | Phase 6 (API) at the latest |
| ADR-005 recorded in `docs/adr/` | Repo owner | Phase 2 |

Draft texts for D-27, the `FED` requirements and ADR-005 are in section 13.

### 3.3 Product conflict to resolve

The PRD lists **NG-08 "AI features on patient data"** as a non-goal, and C-03 / NFR-PRIV-002 forbid sending
patient data to AI tools. Federated training keeps patient rows inside each hospital and sends only model
parameters, so it is arguably the privacy-preserving answer to those rules, but the non-goal must be revised
explicitly (D-27) before the feature is presented as part of the product.

---

## 4. Current repo state (verified 2026-12-11)

### 4.1 Reusable today

| What | Where |
|---|---|
| Workflow definitions, runs, one answer per target (decline needs a reason) | [00006_workflows.sql](../backend/db/migrations/00006_workflows.sql) |
| Hospital directory (`peers`, with `is_self`), outbox, inbox and audit tables | [00001_platform.sql](../backend/db/migrations/00001_platform.sql) |
| Patients (age from `dob`, `sex`, `department_id`, `status`) and vitals | [00003_patients.sql](../backend/db/migrations/00003_patients.sql), [00004_records.sql](../backend/db/migrations/00004_records.sql) |
| Go service layers api → domain → store, OpenAPI with generated strict server | [backend/AGENTS.md](../backend/AGENTS.md), [api/server.go](../backend/internal/node/api/server.go) |
| Demo seed, run when `SAGA_DEMO=1`; `hospital_a`/`b`/`c` play CHU Alger / Oran / Constantine | [seed/seed.go](../backend/internal/node/seed/seed.go) |
| Compose stack: hub + 3 hospitals, a private network per hospital and a shared `saga-wan` | [docker-compose.yml](../deploy/compose/docker-compose.yml) |
| The node already holds a NATS connection to its local leaf (reported in `/healthz`) | [cmd/node/main.go](../backend/cmd/node/main.go) |
| mTLS helpers (TLS 1.3, peer identity) | [platform/mtls](../backend/internal/platform/mtls/mtls.go) |
| Failure drills: `make partition H=a`, `make heal H=a` | [Makefile](../Makefile) |

### 4.2 Missing (blockers)

| Gap | Evidence | Impact on FL |
|---|---|---|
| **Workflow backend not built** | `ListWorkflows`, `ExecuteWorkflow`, `RespondToRequest`, `ListHospitals` … all return 501 in [unimplemented.go](../backend/internal/node/api/unimplemented.go) | FL uses its own invitation flow for now (FL-D16) |
| **No messaging between hospitals** | `outbox/`, `inbox/`, `grpc/` hold only a package comment; the only proto is a placeholder `Ping` ([health.proto](../backend/proto/node/v1/health.proto)) | Invitations, updates and models can't travel yet; FL goes through `fl.Transport` (FL-D17) |
| **Node image can't reach Docker** | Distroless, non-root, no Docker CLI ([node.Dockerfile](../backend/docker/node.Dockerfile)); compose has no socket, proxy or job volume | Phase 2 adds the runner, proxy and volume |
| **Nothing for FL exists** | No trainer, tables, Go package, endpoints or screens | Phases 1–8 |

### 4.3 Why the current seed data can't prove FL

- Every hospital gets the **same patients**: `mockPatients()` uses one fixed random seed (`20261211`) for all
  nodes ([patients_mock.go](../backend/internal/node/seed/patients_mock.go)). Pooling identical data gains nothing.
- Critical and non-critical vitals **don't overlap** (`vitalsFor`: heart rate 104–128 vs 62–94, systolic
  88–100 vs 112–138, SpO2 88–93 vs 95–99). One hospital alone already reaches 100%, so there's nothing to improve.
- Only about 242 patients per hospital; vital values are stored as text.

Hence FL-D14: a separate synthetic dataset per hospital (section 9). The clinical seed stays as it is; it's
only used for **predictions** on real patient rows.

---

## 5. Architecture

### 5.1 Inside one hospital

```mermaid
flowchart LR
    subgraph HOSP["hospital a (private network)"]
        WEB["web"] -->|HTTP /api/v1/fl/...| NODE["node (Go)<br/>fl package: sessions, runner, transport"]
        NODE -->|SQL| PG[("postgres<br/>fl_* tables, fl_samples")]
        NODE -->|"HTTP (Docker Engine API)"| PROXY["docker-proxy-a<br/>containers only"]
        PROXY -->|socket| DOCKER["Docker daemon"]
        DOCKER -.->|"create, start, wait, remove"| TRAINER["trainer container<br/>saga/trainer (Python)<br/>no network, read-only FS"]
        NODE ---|"/data/fl"| VOL[("volume saga-fl-jobs-a")]
        TRAINER ---|"/jobs"| VOL
    end
    NODE <-->|"fl.Transport (outbox/inbox or NATS shortcut)"| PEERS["other hospitals' nodes"]
```

- The node writes `job.json` and CSV files into `/data/fl/<job_id>/`, asks Docker (through the proxy) to run
  the trainer with the same volume mounted at `/jobs`, waits for it to exit, reads `result.json`, removes the
  container.
- The trainer never talks to Postgres, NATS or another hospital.
- Only the node talks to other hospitals, and only through `fl.Transport`.

### 5.2 One session across hospitals (MLP, FedAvg)

```mermaid
sequenceDiagram
    autonumber
    participant A as node A (coordinator)
    participant TA as trainer A
    participant B as node B
    participant TB as trainer B
    participant C as node C

    A->>B: fl.session.invited (task, model_kind, rounds, respond_by)
    A->>C: fl.session.invited
    B->>A: fl.session.responded (accepted, n_samples)
    C->>A: fl.session.responded (declined, reason "not enough data")
    A->>B: fl.session.started (participants A, B)
    loop round r = 1..N
        A->>B: fl.round.started (r, global model v(r-1))
        par
            A->>TA: train (own data, global model)
            TA-->>A: update + n_samples
        and
            B->>TB: train (own data, global model)
            TB-->>B: update + n_samples
            B->>A: fl.update.submitted (r, update, n_samples)
        end
        A->>TA: aggregate (updates of round r)
        TA-->>A: global model v(r)
    end
    A->>B: fl.session.completed (final model, metrics)
    Note over A,B: each participant runs predict on its own patients and stores scores
```

The random forest uses the same messages with **one round** and no starting model: each participant trains K
trees, the coordinator's `aggregate` concatenates them.

---

## 6. Federated protocols

### 6.1 Neural network: FedAvg

- Round 1 starts from a global model initialised by the coordinator (`train` with no input model and zero
  epochs, or a dedicated init; fixed `seed` so it's reproducible).
- In round `r`, each participant loads the global weights, trains `local_epochs` passes on its own training
  rows, and returns its new weights plus `n_samples`.
- Coordinator: `w_global = Σ_k (n_k · w_k) / Σ_k n_k` over the updates received for round `r`.
- **Optional privacy knobs** (in hyperparameters, off by default for the demo):
  - `clip_norm`: each participant clips its update (`w_k − w_global`) to this L2 norm before sending;
  - `noise_multiplier`: Gaussian noise `σ = noise_multiplier · clip_norm` added by the participant (local differential privacy, approximate).
- scikit-learn detail: create `MLPClassifier(hidden_layer_sizes=…, warm_start=True)`, call
  `partial_fit(X[:k], y[:k], classes=[0, 1])` once to allocate the arrays, then overwrite `coefs_` and
  `intercepts_` with the global weights, then run `local_epochs` passes of `partial_fit` over mini-batches.
  Optimiser state resets every round; that's acceptable.

### 6.2 Random forest: ensemble merge

- One round. Each participant trains `n_estimators` trees (scikit-learn `RandomForestClassifier` with
  `bootstrap=True`), then exports each tree's arrays: `children_left`, `children_right`, `feature`,
  `threshold`, `value` (class counts converted to probabilities).
- **Privacy rules applied at export:**
  - `min_samples_leaf ≥ 10`, so every leaf summarises at least 10 patients;
  - split thresholds are **rounded to the task's quantum per feature** (e.g. age to 5 years, heart rate to 5 bpm), so a threshold isn't a real patient's exact value.
- Coordinator `aggregate`: concatenate all trees; each tree keeps its `origin` and a `weight` (default: the
  participant's `n_samples` share; option: its holdout AUC). Cap the total at `max_total_trees`.
- Prediction: our own NumPy traversal of the JSON trees; the score is the weighted mean of tree probabilities
  for class 1. **Never rebuild scikit-learn objects through pickle.**

### 6.3 Round rules (both protocols)

- A round closes when **all participants have submitted**, or when the **round deadline** passes with at
  least `min_participants` updates. Otherwise the round is retried once, then the session fails with
  `not_enough_updates`.
- A participant that misses a round (offline, failed job) is **skipped** for that round and receives the next
  round's global model when it comes back. Late updates for a closed round are ignored and logged.
- Updates are unique per `(session_id, round, peer_id)`; a duplicate delivery is ignored (idempotent).
- If the **coordinator** goes offline, the session pauses. It resumes when the coordinator returns, if its
  deadline hasn't passed. **Known loophole**: there's no coordinator failover.

---

## 7. Training task: `critical_risk`

Tasks are defined **in code** (Go and Python both hold the same registry, versioned together). There's no
user-defined SQL (the same security reasoning as D-05).

| Field | Value |
|---|---|
| Task id | `critical_risk` |
| Question | Will this patient be in `critical` status within 24 h? |
| Label | `label` (0/1) |
| Features (in this order) | `age`, `sex_f`, `dept_cardiology`, `dept_emergency`, `dept_icu`, `dept_pediatrics`, `dept_maternity`, `dept_surgery`, `dept_oncology`, `heart_rate`, `systolic_bp`, `spo2`, `temperature`, `resp_rate` |
| Fixed scaling (FL-D12) | min–max to [0, 1] with these ranges: age 0–100, heart_rate 30–200, systolic_bp 60–220, spo2 70–100, temperature 34–42, resp_rate 5–45; one-hot and `sex_f` as is |
| RF threshold quantum | age 5, heart_rate 5, systolic_bp 5, spo2 1, temperature 0.2, resp_rate 2 |
| Prediction input | latest vitals per patient (text parsed to float; skip the patient if a vital is missing or unparsable), age from `dob`, `sex`, `department_id` |

Default hyperparameters:

| Model kind | Defaults |
|---|---|
| `mlp` | `hidden_layers [16]`, `activation relu`, `learning_rate 0.01`, `batch_size 32`, `local_epochs 5`, `rounds 10`, `clip_norm 0` (off), `noise_multiplier 0` (off), `seed 42` |
| `random_forest` | `n_estimators 20` per hospital, `max_depth 6`, `min_samples_leaf 10`, `max_total_trees 100`, `seed 42` |

Session defaults: `min_participants 2` (the coordinator counts), `respond_by` 10 minutes, `round_timeout` 3 minutes.

---

## 8. Contracts

### 8.1 Trainer container (Go ↔ Python)

**Invocation.** One container per job:
`python -m saga_trainer /jobs/<job_id>/job.json`. The job folder holds every input; the trainer writes
`result.json` into the same folder. All paths in `job.json` are **relative to the job folder**.

**Job folder layout**

```text
<job_id>/
  job.json          written by Go
  train.csv         train: training rows (header = features + label)
  holdout.csv       train, evaluate: holdout rows
  model_in.json     train (MLP rounds >= 1), evaluate, predict, aggregate (previous global, MLP)
  updates/<peer>.json   aggregate: one update per participant
  predict.csv       predict: rows with a row_id column + features
  result.json       written by the trainer
```

**`job.json`**

```json
{
  "schema": "saga.fl.job/v1",
  "job_id": "0193a6f2-...",
  "command": "train",
  "task": "critical_risk",
  "model_kind": "mlp",
  "hyperparams": { "hidden_layers": [16], "local_epochs": 5, "learning_rate": 0.01, "batch_size": 32, "seed": 42 },
  "inputs": { "train": "train.csv", "holdout": "holdout.csv", "model": "model_in.json" },
  "output": "result.json"
}
```

**Commands**

| Command | Inputs | `result.json` on success |
|---|---|---|
| `info` | none | `{ "ok": true, "trainer_version": "1.0.0", "tasks": ["critical_risk"], "model_kinds": ["mlp", "random_forest"] }` |
| `train` | `train`, `holdout`, `model` (optional; MLP only) | `{ "ok": true, "model": <ModelBlob>, "n_samples": 1600, "metrics": { "holdout_auc": 0.81, "holdout_accuracy": 0.88, "train_loss": 0.31 } }` |
| `aggregate` | `updates` (list of `{ "file", "n_samples" }`), `model` (previous global, MLP) | `{ "ok": true, "model": <ModelBlob>, "n_contributors": 3, "n_samples_total": 3200 }` |
| `evaluate` | `model`, `holdout` | `{ "ok": true, "metrics": { "auc": 0.84, "accuracy": 0.89, "f1": 0.62, "n": 400 } }` |
| `predict` | `model`, `predict` | `{ "ok": true, "predictions": [ { "row_id": "…", "score": 0.82 } ] }` |

**Failure.** Exit code `2` = invalid input, `3` = training failed, `1` = unexpected. On failure the trainer
still writes `{ "ok": false, "error": "…" }` when it can. Go treats a missing or unparsable `result.json` as
failure, and a timeout as failure (`timeout`).

**`ModelBlob`**: plain JSON, no pickle, **≤ 512 KiB** (Go rejects bigger blobs):

```json
{ "format": "saga.mlp/v1", "trainer_version": "1.0.0", "task": "critical_risk",
  "features": ["age", "sex_f", "..."], "hidden_layers": [16], "activation": "relu",
  "coefs": [[[0.12, -0.3]], [[0.5]]], "intercepts": [[0.01], [0.2]] }
```

```json
{ "format": "saga.forest/v1", "trainer_version": "1.0.0", "task": "critical_risk",
  "features": ["age", "sex_f", "..."],
  "trees": [ { "origin": "hospital_a", "weight": 0.5,
               "children_left": [1, -1, -1], "children_right": [2, -1, -1],
               "feature": [9, -2, -2], "threshold": [110.0, -2.0, -2.0],
               "value": [[0.8, 0.2], [0.95, 0.05], [0.3, 0.7]] } ] }
```

The trainer **validates** every blob it loads: format, task, feature list identical to the registry, array
shapes consistent, values finite. A blob that fails validation is rejected with exit code `2`.

### 8.2 Docker runner (Go → Docker Engine API)

Package `internal/node/fl/runner` (proposed). Calls the Engine API over HTTP at `FL_DOCKER_HOST` (the
proxy), with a pinned API version prefix. One job at a time per node (a semaphore).

1. Create `<FL_JOBS_DIR>/<job_id>/` and write the inputs.
2. `POST /containers/create` with:
   - `Image`: `FL_TRAINER_IMAGE`
   - `Cmd`: `["python", "-m", "saga_trainer", "/jobs/<job_id>/job.json"]`
   - `User`: `65532:65532` (the distroless `nonroot` uid, so both containers can read and write the job folder)
   - `Labels`: `saga.fl.job=<job_id>`, `saga.hospital=<HOSPITAL_ID>`
   - `HostConfig`: `Mounts` (volume `FL_JOBS_VOLUME` at `/jobs`), `NetworkMode: "none"`, `ReadonlyRootfs: true`, `Tmpfs: {"/tmp": ""}`, `Memory: 1 GiB`, `NanoCpus: 2e9`, `CapDrop: ["ALL"]`, `SecurityOpt: ["no-new-privileges"]`
3. `POST /containers/{id}/start`, then `POST /containers/{id}/wait` under a context timeout (`FL_TRAINER_TIMEOUT`, default 5 min).
4. Read the last 200 lines of logs, then `DELETE /containers/{id}?force=true` (always, also on failure).
5. Read and validate `result.json`; record the job in `fl_jobs`.
6. On node start-up, remove leftover containers carrying `saga.hospital=<HOSPITAL_ID>`.

The runner sits behind an interface so the domain can be tested with a fake, and so it can be swapped for a
subprocess runner if the owner refuses socket access (section 2.1):

```go
// Runner runs one trainer job and returns its parsed result.
type Runner interface {
    Run(ctx context.Context, job Job) (Result, error)
}
```

### 8.3 Messages between hospitals

Every message uses the SAGA event envelope ([architecture.md, core rules](architecture.md#core-rules)):
`event_id` (UUIDv7), `origin`, `aggregate = "fl_session"`, `aggregate_id = session_id`, `version`, `hlc`,
`type`, `schema_version = 1`, `data`. Delivery may repeat; receivers are idempotent on `event_id` and on the
natural keys below.

| `type` | From → to | `data` | Idempotency key |
|---|---|---|---|
| `fl.session.invited` | coordinator → targets | `session_id`, `task`, `model_kind`, `protocol` (`fedavg` / `ensemble_merge`), `hyperparams`, `rounds`, `min_participants`, `respond_by`, `round_timeout_s`, `trainer_version`, `legal_basis = "public_interest"` | `session_id` |
| `fl.session.responded` | target → coordinator | `session_id`, `peer_id`, `decision` (`accepted` / `declined`), `reason` (required when declined), `n_samples`, `trainer_version` | `(session_id, peer_id)` |
| `fl.session.started` | coordinator → participants | `session_id`, `participants` (peer ids, coordinator included) | `session_id` |
| `fl.round.started` | coordinator → participants | `session_id`, `round`, `global_model` (`ModelBlob` or `null`), `deadline` | `(session_id, round)` |
| `fl.update.submitted` | participant → coordinator | `session_id`, `round`, `peer_id`, `model` (`ModelBlob`), `n_samples`, `metrics` | `(session_id, round, peer_id)` |
| `fl.session.completed` | coordinator → participants | `session_id`, `final_model` (`ModelBlob`), `rounds_done`, `metrics_by_peer` | `session_id` |
| `fl.session.failed` | coordinator → participants | `session_id`, `reason` (`not_enough_participants`, `not_enough_updates`, `cancelled`, `trainer_error`) | `session_id` |
| `fl.capabilities.published` | every hospital → all | `peer_id`, `trainer_version`, `capabilities: [ { task, model_kind, n_samples } ]`, `updated_at` | `(peer_id, updated_at)` |

Blobs are ≤ 512 KiB, so every message stays under NATS's default 1 MiB payload limit.

### 8.4 Transport

```go
// Transport delivers FL messages to other hospitals. Send must not block on the network:
// it queues the message and returns.
type Transport interface {
    Send(ctx context.Context, to []uuid.UUID, ev Event) error
}
// Incoming messages are dispatched to fl.Service.Handle(ctx, ev), which is idempotent.
```

| Option | When | Notes |
|---|---|---|
| **A. Outbox/inbox** ([nats-architecture.md](nats-architecture.md)) | Target; use it as soon as it exists | Write the FL row and the outbox row in one transaction; apply incoming events through the inbox |
| **B. Temporary NATS shortcut** | If A isn't ready when phase 5 starts | Publish to `saga.fl.<to_hospital_id>` on the node's existing NATS connection (routed by the dev hub); subscribe to `saga.fl.<self>`. Messages sent while a peer is offline are lost, so **senders re-send**: the coordinator re-sends `round.started` every 30 s to participants that haven't submitted; a participant re-sends its update until it sees the next round or completion. Receivers are idempotent anyway |

Option B is a stopgap that breaks the "outbox for every inter-hospital event" rule. It must be behind the
interface, marked temporary in code, and listed in section 12.

### 8.5 Session states

Coordinator side:

```text
inviting --(respond_by passed or all answered)--> accepted >= min_participants ? training : failed(not_enough_participants)
training: round r = 1..N
    waiting_updates --(all submitted, or deadline with >= min_participants)--> aggregating --> (r < N ? next round : completed)
    waiting_updates --(deadline, too few updates)--> retry once --> failed(not_enough_updates)
any state --(cancel)--> failed(cancelled)
```

Participant side: `invited → accepted | declined → training (round r: training_local → submitted) → completed | failed`.

---

## 9. Synthetic training data

Generated by the Go seed (new file in `backend/internal/node/seed/`, only when `SAGA_DEMO=1`), stored in
`fl_samples`, with a **deterministic random seed per hospital** (derived from `HOSPITAL_ID`).

**Ground truth shared by all hospitals.** A latent risk
`p = sigmoid(β · f(features) + ε)` with the **same β everywhere**, so there's a common signal to learn.
Vitals are drawn from **overlapping** distributions conditioned on department and age; the label is drawn
from `p`. Target accuracy for one hospital alone: roughly 0.70–0.85 AUC, not 1.0.

**Different patient mix per hospital (non-IID):**

| Hospital | Rows | Mix | Positive rate |
|---|---|---|---|
| `hospital_a` (CHU Alger) | 2,000 | adults, cardiology and ICU heavy, older | about 15% |
| `hospital_b` (CHU Oran) | 1,200 | pediatrics and maternity heavy, younger | about 6% |
| `hospital_c` (CHU Constantine) | 600 | emergency and surgery, few positives | about 10% |

- 80/20 split into `train` and `holdout` per hospital.
- A **network test set** (about 1,000 rows drawn from all three mixes, same fixed seed at every node, used
  only for evaluation, never for training) shows how well each model generalises.
- **Demo claim to verify in phase 1**: for every hospital, and most visibly for `hospital_c`, the federated
  model beats the model trained on its data alone on the network test set, for both MLP and random forest.
  Tune the generator until this holds, then freeze its parameters.

The Python simulator (phase 1) must use **the same generator spec**. Write the spec once (β, distributions,
mixes) as a JSON file in the trainer package, and have the Go seed read the same values (copied into a Go
constant table, with a test that both match).

---

## 10. Data model (proposed migration)

A new goose migration (next number after the last committed one). Never edit committed migrations. Follow
[guides/backend/database.md](../guides/backend/database.md).

```sql
-- What each hospital can train (self and peers, from fl.capabilities.published).
CREATE TABLE fl_capabilities (
    peer_id          uuid NOT NULL REFERENCES peers(id),
    task             text NOT NULL,
    model_kind       text NOT NULL CHECK (model_kind IN ('mlp','random_forest')),
    trainer_version  text NOT NULL,
    n_samples        integer NOT NULL CHECK (n_samples >= 0),
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (peer_id, task, model_kind)
);

-- One training session. home_peer_id = coordinator (single writer of the global model).
CREATE TABLE fl_sessions (
    id               uuid PRIMARY KEY,
    home_peer_id     uuid NOT NULL REFERENCES peers(id),
    task             text NOT NULL,
    model_kind       text NOT NULL CHECK (model_kind IN ('mlp','random_forest')),
    protocol         text NOT NULL CHECK (protocol IN ('fedavg','ensemble_merge')),
    hyperparams      jsonb NOT NULL DEFAULT '{}',
    rounds           integer NOT NULL CHECK (rounds > 0),
    current_round    integer NOT NULL DEFAULT 0,
    min_participants integer NOT NULL DEFAULT 2,
    respond_by       timestamptz NOT NULL,
    round_timeout_s  integer NOT NULL DEFAULT 180,
    trainer_version  text NOT NULL,
    status           text NOT NULL CHECK (status IN ('inviting','training','completed','failed','invited','accepted','declined')),
    failure_reason   text,
    launched_by      uuid REFERENCES staff(id),
    final_model_id   uuid,
    hlc              bigint NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- Invited hospitals and their answer (decline needs a reason, like run_responses).
CREATE TABLE fl_session_peers (
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    peer_id          uuid NOT NULL REFERENCES peers(id),
    decision         text NOT NULL DEFAULT 'invited' CHECK (decision IN ('invited','accepted','declined','no_answer')),
    reason           text,
    n_samples        integer,
    last_round       integer NOT NULL DEFAULT 0,
    answered_at      timestamptz,
    PRIMARY KEY (session_id, peer_id),
    CHECK (decision <> 'declined' OR coalesce(reason, '') <> '')
);

-- Global model versions (coordinator) and the final model replica (participants).
CREATE TABLE fl_models (
    id               uuid PRIMARY KEY,
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    round            integer NOT NULL,
    blob             jsonb NOT NULL,
    metrics          jsonb NOT NULL DEFAULT '{}',
    is_final         boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, round)
);

-- Updates received by the coordinator. Blob may be cleared after aggregation (minimisation).
CREATE TABLE fl_updates (
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    round            integer NOT NULL,
    peer_id          uuid NOT NULL REFERENCES peers(id),
    blob             jsonb,
    n_samples        integer NOT NULL,
    metrics          jsonb NOT NULL DEFAULT '{}',
    received_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, round, peer_id)
);

-- Trainer jobs run by this node (debugging and demo).
CREATE TABLE fl_jobs (
    id               uuid PRIMARY KEY,
    session_id       uuid REFERENCES fl_sessions(id),
    command          text NOT NULL CHECK (command IN ('info','train','aggregate','evaluate','predict')),
    status           text NOT NULL CHECK (status IN ('running','ok','failed','timeout')),
    exit_code        integer,
    log_tail         text NOT NULL DEFAULT '',
    started_at       timestamptz NOT NULL DEFAULT now(),
    finished_at      timestamptz
);

-- Synthetic training rows of this hospital (never replicated).
CREATE TABLE fl_samples (
    id               uuid PRIMARY KEY,
    task             text NOT NULL,
    split            text NOT NULL CHECK (split IN ('train','holdout','network_test')),
    age              real NOT NULL,
    sex              text NOT NULL CHECK (sex IN ('F','M')),
    department_id    text NOT NULL,
    heart_rate       real NOT NULL,
    systolic_bp      real NOT NULL,
    spo2             real NOT NULL,
    temperature      real NOT NULL,
    resp_rate        real NOT NULL,
    label            boolean NOT NULL
);
CREATE INDEX fl_samples_task_split ON fl_samples (task, split);

-- Batch predictions on this hospital's patients (FL-D13).
CREATE TABLE fl_predictions (
    patient_id       uuid NOT NULL REFERENCES patients(id),
    task             text NOT NULL,
    model_id         uuid NOT NULL REFERENCES fl_models(id),
    score            real NOT NULL CHECK (score BETWEEN 0 AND 1),
    computed_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (patient_id, task)
);
```

Notes:

- `vitals` has no respiratory rate today. For predictions, either add it to the seed's vitals, or let the
  task treat a missing `resp_rate` as the middle of its range. Decide in phase 3; the simplest is to add it to
  the seed.
- When FL joins the Workflows screens (after FL-D16), a later migration adds `'model'` to
  `workflows.resource_type` and links `fl_sessions` to `workflow_runs`.
- Write an audit event for: session launched, answer given, round aggregated, final model received,
  predictions computed (naming the task, not each patient).

---

## 11. API, web and compose

### 11.1 HTTP API (proposed; OpenAPI first, then `make gen-openapi` and `make gen-openapi-ts`)

| Method and path | Purpose |
|---|---|
| `GET /fl/tasks` | Tasks, model kinds, default hyperparameters, and for each the hospitals able to take part (from `fl_capabilities`) |
| `GET /fl/capabilities` | This hospital's and the peers' capabilities |
| `POST /fl/sessions` | Launch: `{ task, model_kind, targets?: [peer_id], rounds?, hyperparams?, min_participants? }` → `202` with the session |
| `GET /fl/sessions` | List; filters `role` (`coordinator` / `participant`), `status` |
| `GET /fl/sessions/{id}` | Detail: peers and answers, rounds with metrics, jobs |
| `POST /fl/sessions/{id}/respond` | Participant answer: `{ decision, reason? }` (reason required to decline) |
| `POST /fl/sessions/{id}/cancel` | Coordinator cancels |
| `GET /patients/{id}/predictions` | Latest scores for this patient |

- Add an `fl` kind to the server-sent `/events` stream so screens refresh live.
- Who may launch and answer: network admins for now (temporary, like the current role list; see D-23 in the PRD).
- Follow [guides/backend/http-api.md](../guides/backend/http-api.md) and [guides/contracts.md](../guides/contracts.md).

### 11.2 Web (`make new-feature NAME=federated`)

Follow [guides/frontend/feature-modules.md](../guides/frontend/feature-modules.md) and the `saga-ui` skill.

- **Training** page:
  - tasks, with the hospitals able to take part;
  - a launch dialog: task, model kind, target hospitals filtered by capability, rounds;
  - tabs Incoming (invitations, accept or decline with a required reason), Outgoing, History.
- **Session detail:** participants and their answers; round progress; a chart of loss and AUC per round; a
  comparison of "this hospital alone" vs "federated", per hospital.
- **Patient record:** a chip "Critical risk 0.82 · federated model, round 10". Alert red only for a high
  score, always with an icon and a label (NFR-INT-003).
- All strings in Arabic, French and English ([guides/frontend/i18n.md](../guides/frontend/i18n.md)).

### 11.3 Repo and compose changes

- New top-level area `trainer/` (owner approval): the Python package `saga_trainer`, pinned
  `requirements.txt` (numpy, scipy, scikit-learn, exact versions), `Dockerfile` (python:3.12-slim, user
  65532, no pip at runtime), pytest tests, the simulator `sim/`. Add it to the repo map in
  [AGENTS.md](../AGENTS.md) and to the CI and `make check` once approved.
- Makefile (proposed): a target to build the trainer image (also run by the existing build target), one to
  run the trainer tests, one to run the simulator.
- Node Dockerfile: create `/data/fl` owned by `nonroot`, like `/data/files` today.
- Compose, per hospital (shown for `a`):

```yaml
  docker-proxy-a:
    image: tecnativa/docker-socket-proxy:<pinned-version>   # owner approval
    environment: { CONTAINERS: 1, POST: 1, IMAGES: 0, NETWORKS: 0, VOLUMES: 0, EXEC: 0, INFO: 0 }
    volumes: ["/var/run/docker.sock:/var/run/docker.sock:ro"]
    networks: [hospital-a]

  node-a:
    environment:
      FL_DOCKER_HOST: tcp://docker-proxy-a:2375
      FL_TRAINER_IMAGE: saga/trainer:dev
      FL_JOBS_VOLUME: saga-fl-jobs-a
      FL_JOBS_DIR: /data/fl
      FL_TRAINER_TIMEOUT: 5m
    volumes: [files-a:/data/files, fl-jobs-a:/data/fl]

  trainer:                       # built, never started by `up`
    build: { context: ../../trainer }
    image: saga/trainer:dev
    profiles: [tools]

volumes:
  fl-jobs-a: { name: saga-fl-jobs-a }   # explicit name: the node passes it to Docker
```

- New env vars go into `.env.example` and the node config ([guides/backend/config-env.md](../guides/backend/config-env.md)).
- The trainer image is built locally and never pulled at runtime (hospitals work offline).
- Docker Desktop on Windows and macOS exposes `/var/run/docker.sock` to Linux containers, so the same compose
  file works on every developer machine.

---

## 12. Privacy, security and accepted loopholes

**Controls in the design:**

- Patient rows never leave the hospital; only model parameters and sample counts travel.
- The trainer has no network, a read-only filesystem, no capabilities, CPU and memory limits, and sees only
  the job folder.
- No pickle; every received blob is validated against the task's feature list and shapes; blobs ≤ 512 KiB.
- Random forest leaves summarise ≥ 10 patients; thresholds are rounded.
- Optional update clipping and noise for the MLP.
- Only invited, accepted hospitals can submit updates; the sender is identified by the transport (mTLS
  identity once outbox/inbox or gRPC is in place).
- Every launch, answer, round and prediction batch is audited; the legal basis is `public_interest`.

**Accepted loopholes (hackathon), to state honestly in the solution document:**

| Loophole | Mitigation later |
|---|---|
| Weights can leak information about training rows (membership inference, inversion) | Turn on clipping + noise with a proper privacy budget; secure aggregation |
| Tree thresholds and leaf statistics reveal more than averaged weights | Coarser quanta, larger `min_samples_leaf`, or drop trees for sensitive tasks |
| A malicious hospital can poison the model | Robust aggregation (coordinate-wise median, trimmed mean); drop trees that hurt the coordinator's holdout |
| The coordinator sees each participant's individual update | Secure aggregation |
| No coordinator failover; the session pauses | Hand over coordination to another participant |
| Docker socket proxy still lets the node create any container | Production: a dedicated runner service, or the subprocess runner |
| Temporary NATS shortcut (option B) bypasses the outbox | Move to outbox/inbox |
| Synthetic data only; no clinical validation | Out of scope |

---

## 13. Draft texts for the PRD and ADR

**D-27 (PRD decision log, `saga-docs`):** "Hospitals may train shared prediction models by federated learning,
launched as a workflow-style request that targeted hospitals accept or refuse. Patient data never leaves a
hospital; only model parameters travel, and training runs on each hospital's node. Revises NG-08 for
federated training only; sending patient data to an external AI service stays forbidden (C-01, C-03,
NFR-PRIV-002)."

**New requirement area `FED` (draft):**

- **FR-FED-001 [S]** The system shall publish, per hospital, the tasks and model kinds it can train, its trainer version and its sample count.
- **FR-FED-002 [S]** The system shall let an authorised user launch a federated training session for a task and model kind, targeting only hospitals able to take part.
- **FR-FED-003 [S]** WHEN a hospital is invited, an authorised user shall accept or decline; declining requires a reason.
- **FR-FED-004 [S]** The system shall train on each participant's own data on its own node; no patient row shall leave the hospital.
- **FR-FED-005 [S]** The coordinator alone shall produce the global model versions; participants shall receive the final model read-only.
- **FR-FED-006 [S]** The system shall keep training when a participant is offline for a round, and resume it when it returns.
- **FR-FED-007 [S]** The system shall show, per session, participants, round progress and each hospital's metrics alone vs federated.
- **FR-FED-008 [S]** The system shall compute predictions locally with the final model and show them with the model and round used.
- **FR-FED-009 [M]** The system shall audit every launch, answer, aggregation and prediction batch.
- **FR-FED-010 [M]** The system shall reject a received model that doesn't match the task's format and size limits.

**ADR-005 (`docs/adr/`, from the template):** "Federated training with a Python trainer container started per
job". Context: sections 1–3. Decision: FL-D5 to FL-D9. Consequences: Python enters the repo; Docker socket
access through a proxy; trainer contract independent of the runner; fallback is the subprocess runner.

---

## 14. Implementation plan

Each phase is one issue and one branch (`feat/<issue>-<slug>`). Phases 1, 2 and 3 can run in parallel once
the contracts in section 8 are agreed.

| Phase | Scope | Depends on | Done when |
|---|---|---|---|
| **0. Approvals and docs** | Owner approvals (3.2); ADR-005; D-27 and `FED` in the PRD | — | Approvals recorded in section 16 |
| **1. Trainer (Python)** | `trainer/` package with the five commands, JSON blobs, validation, MLP FedAvg, forest merge; pytest; **simulator**: generate the 3 hospital datasets from the shared spec, run local-only vs federated for both models, print the comparison | 0, contract 8.1 | Tests pass; the simulator shows federated > local-only on the network test set for all 3 hospitals and both models; generator spec frozen |
| **2. Docker runner** | `fl/runner` (Engine API over `net/http`, limits, cleanup), compose proxy and volume, node Dockerfile `/data/fl`, trainer image build target | 0, contract 8.1 | Integration test: the node runs `info` and `train` on a tiny CSV through the proxy; container removed afterwards; timeout path tested with a fake Docker API (`httptest`) |
| **3. Data** | Migration (section 10); sqlc queries; seed of `fl_samples` per hospital from the frozen spec; task registry in Go; CSV extraction; prediction feature extraction from patients and vitals | 1 (frozen spec) | Each node seeds its own different dataset; the extracted CSV matches the Python simulator's for the same hospital |
| **4. Session engine** | `fl` domain: state machine (8.5), round rules (6.3), idempotent handlers, audit; first in a **single-process test** with three fake hospitals wired through an in-memory `Transport` | 2, 3 | Table-driven tests: happy path, decline with reason, participant offline for a round, duplicate update, too few participants, coordinator cancel |
| **5. Transport and capabilities** | `fl.Transport` with option A if outbox/inbox exists, else option B; publish capabilities at start-up and on change | 4 | Across the 3-hospital compose stack: a session completes; `make partition H=c` mid-session, then `make heal H=c`: session still completes, no duplicate updates |
| **6. HTTP API** | OpenAPI (11.1), generated code, handlers, SSE `fl` events | 4, D-27 | Endpoints tested; contract regenerated for web |
| **7. Web** | `federated` feature (11.2) | 6 | Launch, accept or decline, live rounds, comparison chart, in three languages |
| **8. Predictions** | Batch `predict` on completion, `fl_predictions`, patient record chip, audit | 5, 6 | The chip shows a score from the federated model; the audit lists the prediction batch |
| **9. Demo hardening** | Demo script (section 15) rehearsed twice; README section | all | Two clean rehearsals |

Suggested split for a team of four:

| Person | Lane |
|---|---|
| 1 | Phase 1 (trainer, simulator) |
| 2 | Phase 2 (runner, compose), then phase 5 |
| 3 | Phase 3 (data), then phase 4 |
| 4 | Phase 6 contract draft, then phase 7 (web); phase 8 with person 3 |

**Testing:**

- **Python:**
  - averaging identical models returns the same model;
  - the average is weighted by `n_samples`;
  - merging N forests of K trees gives N·K trees (capped);
  - a blob with a wrong feature list is rejected;
  - no `pickle` import anywhere (a test greps for it).
- **Go:**
  - runner against a fake Engine API;
  - state machine tables;
  - idempotency on every natural key;
  - blob size limit.
- **System:** the phase 5 partition drill.

---

## 15. Demo script (target)

1. Show the Training page at CHU Alger: task `critical_risk`, and the hospitals able to take part (Oran,
   Constantine).
2. Launch an MLP session to both. Oran accepts. Constantine declines once with a reason, to show the rule,
   then a second session where it accepts.
3. Watch the rounds advance live; cut Constantine with `make partition H=c` during round 3; the round closes
   without it; `make heal H=c`; it rejoins in a later round.
4. Show the comparison: Constantine alone vs federated on the network test set.
5. Run a random forest session: one round, merged forest, the same comparison.
6. Open a patient record at Constantine: the critical-risk chip from the federated model.
7. Open the audit log: launch, answers, rounds, prediction batch. Point out that no patient row left any
   hospital.

---

## 16. Implementation status

| Item | Status | Notes |
|---|---|---|
| Owner approval: Python and `trainer/` | Pending | |
| Owner approval: trainer image | Pending | |
| Owner approval: socket proxy image and Docker socket access | Pending | If refused: subprocess runner (section 2.1) |
| D-27 and `FED` in the PRD | Pending | `saga-docs` |
| ADR-005 | Pending | |
| Phase 1 Trainer | Not started | |
| Phase 2 Docker runner | Not started | |
| Phase 3 Data | Not started | |
| Phase 4 Session engine | Not started | |
| Phase 5 Transport and capabilities | Not started | Transport option (A or B) to record here |
| Phase 6 HTTP API | Not started | |
| Phase 7 Web | Not started | |
| Phase 8 Predictions | Not started | |
| Phase 9 Demo hardening | Not started | |

## 17. Open questions

1. Is anyone building the outbox/inbox or the workflow backend now? This decides transport option A or B and
   when FL joins the Workflows screens.
2. Who may launch and answer sessions until configurable roles exist: network admins only?
3. Does the trainer go in a top-level `trainer/` or under `backend/`? (Proposed: top level; `backend/` is
   Go only.)
4. Respiratory rate: add it to the seed vitals, or treat it as missing for predictions?
5. Should participants also keep the intermediate global models, or only the final one? (Proposed: final only.)
