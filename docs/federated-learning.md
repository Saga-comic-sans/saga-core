# Federated learning between hospitals (design)

> **Status: Planned. Nothing in this document is built yet.** Design agreed on 2026-12-11, **revised on
> 2026-12-12** against `master` at `72a0ffa` and the pushed, unmerged branch `feat/workflows-network-requests`
> (`ee7bfbd`). It is the brief for the Claude Code sessions that will implement the feature. Update the
> [implementation status](#16-implementation-status) table as phases land. What changed in the revision:
> [section 18](#18-revision-history).

## 0. How to use this document (for Claude sessions)

- This document is the **single source of context** for the federated learning (FL) feature. Read it fully
  before working on any FL task, then read the repo rules: [AGENTS.md](../AGENTS.md), the guides of the area
  you touch ([guides/README.md](../guides/README.md)), [architecture.md](architecture.md),
  [events.md](events.md), [nats-architecture.md](nats-architecture.md) and
  [ADR-005](adr/005-no-replicas-targeted-sends.md).
- The repo rules and ADRs win over this document. If this document and a rule disagree, **stop and ask the owner**.
- Several steps need the **owner's approval first** (section 3.2). Don't add Python, a new Docker image or a
  new third-party image until the approval is recorded in section 16.
- Work **one phase at a time** (section 14). Each phase has its own scope and acceptance criteria. Don't build
  ahead.
- Contracts in section 8 are the agreement between the people working in parallel. Change a contract here
  first, then in code.
- Before coding, check that section 4 still matches the repo (`git log`, the ADR list, the last migration
  number). If it doesn't, fix this document first.
- Never commit or push unless the user asks. `make check` must pass before you report a phase done.

---

## 1. Summary

Hospitals in the SAGA network can **train a machine learning model together without sharing patient data**.
One hospital launches a training run **as a workflow** (a network request): it picks a model and a task, and
only the hospitals that **can** take part (they run the needed model and hold the needed data) are offered as
targets. Those hospitals **accept or decline** (declining needs a reason) through the normal Incoming requests
screen. Accepted hospitals train on their own data, on CPU, inside their own node. Only model parameters
travel. The hospital that launched the run averages or merges them into the global model, and every
participant receives the final model to make predictions on its own patients.

Hackathon scope: a proof of concept with **two model kinds** on **one prediction task**:

| Model kind | Library | Federated protocol |
|---|---|---|
| Small neural network (MLP) | scikit-learn `MLPClassifier` | **FedAvg**, several rounds |
| Random forest | scikit-learn `RandomForestClassifier` (trees built per hospital) | **Ensemble merge**, one round |

Training runs in a **Python trainer container** that the Go node starts for each job, then removes. No torch,
no GPU, small synthetic datasets.

Known loopholes are accepted for the hackathon and listed in section 12.

---

## 2. Decisions taken

| # | Decision | Why |
|---|---|---|
| FL-D1 | FL is launched **as a workflow run**: one hospital launches, the targets accept or decline with a reason | The user's vision; same mental model as every SAGA exchange (D-03, D-12) |
| FL-D2 | **Capability-based targeting**: each hospital broadcasts which tasks and model kinds it can train, its trainer version and its sample count. The launch dialog only offers hospitals that qualify | Not all hospitals have the same models or data |
| FL-D3 | **No central server.** The launching hospital is the **coordinator of that session only** and alone produces the global model versions. Participants send updates to it. Any hospital can launch its own session. Per [ADR-005](adr/005-no-replicas-targeted-sends.md), what a participant receives (the session, the final model) is **stored as its own row with `origin_peer_id` = the coordinator** and is read-only there, like a received workflow definition ([ADR-007](https://github.com/Saga-comic-sans/saga-core/blob/feat/workflows-network-requests/docs/adr/007-workflow-definitions-published-to-peers.md), on the workflow branch) | Brief: no central authority; no replicas |
| FL-D4 | The coordinator also **trains on its own data** (it is a participant too) | It has data; it should benefit |
| FL-D5 | **Python trainer in its own Docker image**, started per job by the Go node, then removed. The team chose this over a subprocess in the node image or a sidecar, **for isolation during development** | Keeps Python and its dependencies off the Go image and off developers' machines |
| FL-D6 | The Go node starts the trainer through the **Docker Engine HTTP API**, using Go's standard `net/http`, behind a **socket proxy** limited to container operations | No new Go module (AGENTS.md rule 5); limits what the node can ask Docker to do |
| FL-D7 | The trainer has **no network and no database access**. Go extracts the rows, writes them to the job folder, and reads back the result | Privacy argument: the trainer only sees what Go gives it. Python stays stateless |
| FL-D8 | Python owns the model logic through **five commands**: `info`, `train`, `aggregate`, `evaluate`, `predict`. Go treats model parameters as an **opaque JSON blob** (with a size limit) | Go stays model-agnostic; a new model kind is a new Python module |
| FL-D9 | **No pickle anywhere.** Models are serialised as plain JSON arrays (MLP weights, tree node arrays) and rebuilt by our own code | Unpickling a model received from another hospital means running its code (remote code execution) |
| FL-D10 | **Neural network: FedAvg** (average of weights, weighted by sample count) over N rounds | Standard, simple, works with scikit-learn's MLP |
| FL-D11 | **Random forest: one-shot ensemble merge.** Each hospital trains K trees; the coordinator concatenates them into one forest. **Trees are never averaged** | Trees can't be averaged; federated gradient boosting needs many round trips and is out of scope |
| FL-D12 | **Fixed feature scaling** defined by the task (known clinical ranges), not learned per hospital | Per-hospital standardisation would give each hospital different inputs for the same weights |
| FL-D13 | **Batch predictions**: after a session completes, each participant scores its patients once and stores the scores. The UI reads the table; no Python call per page view | Starting Python and importing scikit-learn takes about 0.5–1 s |
| FL-D14 | A **separate synthetic training dataset per hospital**, different by design (non-IID) and with overlapping values; the clinical demo data stays as it is | The mock patients are identical on every node and perfectly separable (section 4.3) |
| FL-D15 | One task for both models in the hackathon: **`critical_risk`**: will this patient become critical in the next 24 h? | One dataset, two protocols, and the two models can be compared in the demo |
| FL-D16 | *(revised 2026-12-12)* **Invitation and answers reuse workflow runs.** A training definition is a workflow with `resource_type = 'model'`; launching it sends `run.created`, answers come back as `run.answered`, and the coordinator marks the run **fulfilled** when training completes (`run.fulfilled` reaches the participants). **The session id is the run id**, which is the same on every node. Only the training traffic uses new `fl.*` events | The workflow backend and its events now exist (branch `feat/workflows-network-requests`); reusing them gives FL the Incoming/Outgoing screens, notifications and decline-with-reason for free |
| FL-D17 | *(revised 2026-12-12)* **Messages go through the existing outbox → NATS JetStream → inbox path**: `outbox.Emitter.Emit` in the business transaction, handlers registered in `natsio.Handlers`. No temporary shortcut | Relay, direct mesh, peer consumers, inbox and dead letters are built on `master` (#24, #28) |
| FL-D18 | *(new 2026-12-12)* **The FL engine is decoupled from the workflows domain**: it runs its own loop (like the surveillance `scanLoop` in [cmd/node/main.go](../backend/cmd/node/main.go)) that picks up `model` runs past their answer deadline and drives rounds. The workflows code only gains the new resource type | Keeps changes to a teammate's module to the minimum |
| FL-D19 | *(new 2026-12-12)* **Capabilities travel as a broadcast event** `fl.capabilities.published` to `all`, stored by each receiver as its own rows per origin. Late joiners get it from the 30-day stream replay, the same way as `workflow.published` | ADR-005 (sends stored as own data); no gRPC node service exists yet |

### 2.1 Alternatives considered and rejected

| Alternative | Why not |
|---|---|
| Pure Go models (logistic regression or MLP written by hand) | Viable and needs no Python, but the team wants tree models and scikit-learn |
| Python as a subprocess inside the node image | No Docker socket needed; the team preferred a separate image (FL-D5). **Fallback if the owner refuses socket access**: the trainer contract (section 8.1) doesn't change, only the runner |
| A Python sidecar container always running | One more always-on service per hospital, plus an API to secure |
| PyTorch or Flower | About 2 GB of dependencies; not needed for small CPU models |
| One central aggregator | Forbidden by the brief (no central authority) |
| Averaging trees, or federated XGBoost | Trees can't be averaged; histogram-based federated boosting needs one exchange per split |
| Mounting the raw Docker socket into the node | Equivalent to root on the host; use a socket proxy (FL-D6) |
| FL's own invitation tables and events (the 2026-12-11 plan) | Superseded by FL-D16 now that workflow runs travel between nodes. Fall back to it only if the workflow branch is not merged in time |
| A temporary NATS shortcut for FL messages (the 2026-12-11 plan) | Superseded by FL-D17: the outbox path exists |
| Capabilities in the PD member profile | PD holds static membership metadata (name, city, coordinates); capabilities change with data and versions. Possible later |

---

## 3. Constraints

### 3.1 Repo rules that apply (from [AGENTS.md](../AGENTS.md))

1. Stay inside the phase's scope.
2. Read the guides of the area before editing.
3. HTTP contract first: edit `backend/api/openapi.yaml`, regenerate, then every consumer ([contracts](../guides/contracts.md)).
4. New web features come from `make new-feature NAME=federated`.
5. **The stack is fixed** ([principles](../guides/general/principles.md)): nothing new in `go.mod` or `web/package.json`
   without the owner. **Python is a new language: owner approval required.**
6. Local-first: no replicas (ADR-005), outbox/inbox for every send, never block on another node or PD.
7. No real patient data anywhere; never read or write `.env` files (only `.env.example`).
8. Never edit committed migrations or generated files; never disable a check.
9. `make check` passes before reporting done.

### 3.2 Approvals and prerequisites before building

| Item | From | Needed before |
|---|---|---|
| Python 3.12 + numpy + scipy + scikit-learn in a new `trainer/` area | Repo owner | Phase 1 |
| New image `saga/trainer` built by the repo | Repo owner | Phase 2 |
| Third-party image for the Docker socket proxy (e.g. `tecnativa/docker-socket-proxy`, pinned) and Docker socket access | Repo owner | Phase 2 |
| **Branch `feat/workflows-network-requests` merged into `master`** (workflow definitions, runs and their events) | Its author and the owner | Phase 5 |
| Adding `model` to the workflow resource types (touches the workflows module, see section 10) | Owner and the workflows author | Phase 3 |
| Product decision **D-27** revising non-goal NG-08, and a new requirement area `FED` in the PRD | Product team (PRD in `saga-docs`) | Phase 6 (API) at the latest |
| **ADR-008** recorded in `docs/adr/` (005 and 006 are on `master`, 007 is on the workflow branch) | Repo owner | Phase 2 |

Draft texts for D-27, the `FED` requirements and ADR-008 are in section 13.

### 3.3 Product conflict to resolve

The PRD lists **NG-08 "AI features on patient data"** as a non-goal, and C-03 / NFR-PRIV-002 forbid sending
patient data to AI tools. Federated training keeps patient rows inside each hospital and sends only model
parameters, so it is arguably the privacy-preserving answer to those rules, but the non-goal must be revised
explicitly (D-27). The team is careful about this: [outbreak-surveillance.md](outbreak-surveillance.md)
deliberately keeps the words "AI" and "model" out of that feature to stay outside NG-08. FL **is** machine
learning and can't do the same, so D-27 is required, not optional.

---

## 4. Current repo state (verified 2026-12-12)

### 4.1 Built and reusable

| What | Where | Use in FL |
|---|---|---|
| **Event envelope, outbox emitter, relay, inbox** | [events.md](events.md), `backend/internal/node/outbox`, `backend/internal/node/inbox` | All FL messages (FL-D17) |
| **Direct NATS mesh**: one JetStream server per node, `OUT_<NODE>` stream (30 days), `to-<peer>` consumers, mTLS with per-peer users, poison messages to `dead_letters` after 5 deliveries | [nats-architecture.md](nats-architecture.md), `backend/internal/node/natsio` | Delivery, queuing while a peer is offline |
| **Event handlers by type** (`natsio.Handlers`, wired in [cmd/node/main.go](../backend/cmd/node/main.go)) | `backend/internal/node/natsio/consumer.go` | Register the `fl.*` handlers |
| **HLC** | `backend/internal/platform/hlc` | Filled by `Emit` |
| **PD (Raft) and membership from PD**: peers, consumers and NATS users follow PD; revocation checked | [service-discovery.md](service-discovery.md), [ADR-006](adr/006-nats-permissions-follow-pd.md), `backend/internal/node/cluster` | Only approved, non-revoked hospitals can exchange FL messages |
| **No-replica schema**: `origin_peer_id` (NULL = created here), local `version` for optimistic locking, node ids `node-a/b/c` (`NODE_ID`) | [ADR-005](adr/005-no-replicas-targeted-sends.md), migration `00012_no_replicas_origin_peer.sql` | FL table design (section 10) |
| Patients, records, vitals, resources, search, analytics, notifications, live events (SSE) on the node API | `backend/internal/node/api` | Predictions read patients and vitals; the SSE stream refreshes FL screens |
| Per-hospital seeding precedent: `seed/surveillance.go` derives a different random seed per node | `backend/internal/node/seed/surveillance.go` | Same pattern for the FL dataset (section 9) |
| A background loop precedent: `scanLoop` for surveillance | [cmd/node/main.go](../backend/cmd/node/main.go) | The FL engine loop (FL-D18) |
| Integration tests on a dedicated `saga_test` database; chaos tests on the running stack | `backend/test/integration`, `backend/test/chaos` | FL tests |
| Failure drills: `make partition H=a`, `make heal H=a`, `make cut A=a B=b`, `make link A=a B=b` | [Makefile](../Makefile) | Demo and phase 5 acceptance |

### 4.2 On the unmerged branch `feat/workflows-network-requests`

| What | Use in FL |
|---|---|
| Workflow definitions saved, published to peers (`workflow.published`, `workflow.archived`), stored there as read-only copies (ADR-007) | A "Federated training" definition reaches every hospital |
| Runs launched to chosen targets (`run.created`), answered (`run.answered`, decline needs a reason), fulfilled (`run.fulfilled`); `max_responders` (1, 2, 3, 5) counts the first accepts | Invitation, answers and completion (FL-D16) |
| Event data schemas under `backend/events/v1/<type>.schema.json`, checked by `TestDataSchemas` | The `fl.*` schemas follow the same rule |
| Migration `00018_network_requests.sql` | FL's migration comes after it |
| Web feature `web/src/features/workflows` (builder, inspector, run and review dialogs, request lists) | Training block and launch dialog |

### 4.3 Still missing

| Gap | Impact on FL |
|---|---|
| Workflow resource types are fixed to `bed, equipment, blood, pharmacy, records, staff`, in three places: the `workflows.resource_type` CHECK, the `workflow.published` event schema (`pattern`), and the OpenAPI `ResourceType` enum | FL adds `model` in all three plus the web types (phase 3) |
| No gRPC node service (only `Ping`) | Not needed: FL uses sends only |
| Node image is distroless, non-root, with no Docker access; compose has no socket proxy or job volume | Phase 2 |
| The mock patients are identical on every node and perfectly separable (`patients_mock.go` uses one fixed seed, `20261211`) | Separate FL dataset (section 9) |
| `vitals` has no respiratory rate | Phase 3 decides (section 10) |
| Nothing FL-specific exists | Phases 1–8 |

### 4.4 Other notes

- The assistant now calls an OpenAI-compatible model API (`GRID_BASE_URL`, `GRID_MODEL` in compose), and
  `go.mod` gained langchaingo and etcd. This shows the owner accepts dependencies case by case. It doesn't
  remove the need for the FL approvals in section 3.2.
- `surveillance_alerts` still uses `home_peer_id` while ADR-005 renamed it to `origin_peer_id` on business
  tables. **FL follows ADR-005** (`origin_peer_id`).

---

## 5. Architecture

### 5.1 Inside one hospital

```mermaid
flowchart LR
    subgraph HOSP["node-a (private network hospital-a)"]
        WEB["web"] -->|"HTTP /api/v1"| NODE["node (Go)<br/>fl engine, runner, handlers"]
        NODE -->|SQL| PG[("postgres<br/>fl_* tables, fl_samples, outbox, inbox")]
        NODE -->|"HTTP (Docker Engine API)"| PROXY["docker-proxy-a<br/>containers only"]
        PROXY -->|socket| DOCKER["Docker daemon"]
        DOCKER -.->|"create, start, wait, remove"| TRAINER["trainer container<br/>saga/trainer (Python)<br/>no network, read-only FS"]
        NODE ---|"/data/fl"| VOL[("volume saga-fl-jobs-a")]
        TRAINER ---|"/jobs"| VOL
        NODE -->|"relay: outbox rows"| NATS["nats-a<br/>OUT_NODE_A"]
    end
    NATS <-->|"mTLS, to-peer consumers"| PEERS["nats-b, nats-c"]
```

- The node writes `job.json` and CSV files into `/data/fl/<job_id>/`, asks Docker (through the proxy) to run
  the trainer with the same volume mounted at `/jobs`, waits for it to exit, reads `result.json`, removes the
  container.
- The trainer never talks to Postgres, NATS or another hospital.
- FL messages leave the node only as outbox rows, written in the same transaction as the FL state change.

### 5.2 One session across hospitals (MLP, FedAvg)

```mermaid
sequenceDiagram
    autonumber
    participant A as node-a (coordinator)
    participant TA as trainer A
    participant B as node-b
    participant TB as trainer B
    participant C as node-c

    Note over A,C: earlier: fl.capabilities.published (all) and workflow.published (the training definition)
    A->>B: run.created (training definition, values: model_kind, rounds)
    A->>C: run.created
    B->>A: run.answered (accepted)
    C->>A: run.answered (declined, reason "not enough data")
    Note over A: fl engine: answer deadline passed, accepted >= min_participants
    A->>B: fl.session.started (participants node-a, node-b)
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
    A->>B: run.fulfilled
    Note over A,B: each participant runs predict on its own patients and stores scores
```

The random forest uses the same messages with **one round** and no starting model: each participant trains K
trees, the coordinator's `aggregate` concatenates them.

---

## 6. Federated protocols

### 6.1 Neural network: FedAvg

- Round 1 starts from a global model initialised by the coordinator (fixed `seed`, so it's reproducible).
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

- One round. Each participant trains `n_estimators` trees (`RandomForestClassifier` with `bootstrap=True`),
  then exports each tree's arrays: `children_left`, `children_right`, `feature`, `threshold`, `value`
  (class counts converted to probabilities).
- **Privacy rules applied at export:**
  - `min_samples_leaf ≥ 10`, so every leaf summarises at least 10 patients;
  - split thresholds are **rounded to the task's quantum per feature** (e.g. age to 5 years, heart rate to 5 bpm), so a threshold isn't a real patient's exact value.
- Coordinator `aggregate`: concatenate all trees; each tree keeps its `origin` and a `weight` (default: the
  participant's `n_samples` share; option: its holdout AUC). Cap the total at `max_total_trees`.
- Prediction: our own NumPy traversal of the JSON trees; the score is the weighted mean of tree probabilities
  for class 1. **Never rebuild scikit-learn objects through pickle.**

### 6.3 Round rules (both protocols)

- **Start.** The session starts when every target has answered, or when the run's answer deadline (`due_at`,
  from the definition's danger level) passes, with at least `min_participants` accepted (the coordinator
  counts). Participants are the hospitals whose accept counted (`max_responders`). Otherwise the session
  fails with `not_enough_participants` and the run is left unfulfilled.
- **Close a round.** A round closes when **all participants have submitted**, or when the **round deadline**
  passes with at least `min_participants` updates. Otherwise the round is retried once, then the session fails
  with `not_enough_updates`.
- **Offline participant.** JetStream queues messages in the sender's stream until the receiver is back, so
  nothing is re-sent by hand. A participant that misses a round's deadline is skipped for that round; when it
  comes back it receives the queued `fl.round.started` messages, trains only on the **latest** round, and
  ignores older ones. Updates for a closed round are ignored and logged.
- **Offline coordinator.** Participants' updates wait in their own streams; when the coordinator returns, it
  receives them and continues, if the round deadline policy allows. **Known loophole**: no coordinator
  failover.
- **Idempotency.** Every handler is idempotent on its natural key (section 8.3); the inbox already drops
  duplicate `event_id`s.

---

## 7. Training task: `critical_risk`

Tasks are defined **in code** (Go and Python both hold the same registry, versioned together). There's no
user-defined SQL (the same security reasoning as D-05).

| Field | Value |
|---|---|
| Task id | `critical_risk` (also the training workflow's `resource` value) |
| Question | Will this patient be in `critical` status within 24 h? |
| Label | `label` (0/1) |
| Features (in this order) | `age`, `sex_f`, `dept_cardiology`, `dept_emergency`, `dept_icu`, `dept_pediatrics`, `dept_maternity`, `dept_surgery`, `dept_oncology`, `heart_rate`, `systolic_bp`, `spo2`, `temperature`, `resp_rate` |
| Fixed scaling (FL-D12) | min–max to [0, 1] with these ranges: age 0–100, heart_rate 30–200, systolic_bp 60–220, spo2 70–100, temperature 34–42, resp_rate 5–45; one-hot and `sex_f` as is |
| RF threshold quantum | age 5, heart_rate 5, systolic_bp 5, spo2 1, temperature 0.2, resp_rate 2 |
| Prediction input | this hospital's own patients (`origin_peer_id IS NULL`): latest vitals per patient (text parsed to float; skip the patient if a vital is missing or unparsable), age from `dob`, `sex`, `department_id` |

Default hyperparameters:

| Model kind | Defaults |
|---|---|
| `mlp` | `hidden_layers [16]`, `activation relu`, `learning_rate 0.01`, `batch_size 32`, `local_epochs 5`, `rounds 10`, `clip_norm 0` (off), `noise_multiplier 0` (off), `seed 42` |
| `random_forest` | `n_estimators 20` per hospital, `max_depth 6`, `min_samples_leaf 10`, `max_total_trees 100`, `seed 42` |

Session defaults: `min_participants 2` (the coordinator counts), `round_timeout` 3 minutes. The answer deadline
comes from the training definition's danger level (Medium: 4 h; use **Low or Medium in production, and a
demo definition with a short `response_minutes`**).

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
  updates/<node>.json   aggregate: one update per participant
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
  "trees": [ { "origin": "node-a", "weight": 0.5,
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
   - `Labels`: `saga.fl.job=<job_id>`, `saga.node=<NODE_ID>`
   - `HostConfig`: `Mounts` (volume `FL_JOBS_VOLUME` at `/jobs`), `NetworkMode: "none"`, `ReadonlyRootfs: true`, `Tmpfs: {"/tmp": ""}`, `Memory: 1 GiB`, `NanoCpus: 2e9`, `CapDrop: ["ALL"]`, `SecurityOpt: ["no-new-privileges"]`
3. `POST /containers/{id}/start`, then `POST /containers/{id}/wait` under a context timeout (`FL_TRAINER_TIMEOUT`, default 5 min).
4. Read the last 200 lines of logs, then `DELETE /containers/{id}?force=true` (always, also on failure).
5. Read and validate `result.json`; record the job in `fl_jobs`.
6. On node start-up, remove leftover containers carrying `saga.node=<NODE_ID>`.

The runner sits behind an interface so the domain can be tested with a fake, and so it can be swapped for a
subprocess runner if the owner refuses socket access (section 2.1):

```go
// Runner runs one trainer job and returns its parsed result.
type Runner interface {
    Run(ctx context.Context, job Job) (Result, error)
}
```

### 8.3 Messages between hospitals

All messages use the existing envelope ([events.md](events.md)): `event_id`, `origin`, `to`, `type`,
`aggregate`, `aggregate_id`, `hlc`, `schema_version`, `occurred_at`, `data`. `Emit` fills everything except
`type`, `aggregate`, `aggregate_id`, `to` and `data`. Subjects are `saga.<origin>.to.<target>.<type>`
(broadcast: `to.all`), one message per target. For FL: `aggregate = "fl_session"`,
`aggregate_id` = the run id.

**Reused from the workflow branch** (no change to their data): `workflow.published` (the training definition),
`run.created` (invitation, carrying the definition and the run's `values`), `run.answered` (accept or decline
with a reason), `run.fulfilled` (completion, to the hospitals whose accept counted).

**New types**, each added to `outbox.DefaultRegistry` with schema version 1 and a data schema
`backend/events/v1/<type>.schema.json` (checked by `TestDataSchemas`):

| `type` | From → to | `data` | Receiver does | Idempotency key |
|---|---|---|---|---|
| `fl.capabilities.published` | every node → `all`, at start-up and when its data or trainer version changes | `trainer_version`, `capabilities: [ { task, model_kind, n_samples } ]`, `published_at` | Replaces its `fl_capabilities` rows for that origin if `published_at` is newer | `(origin, published_at)` |
| `fl.session.started` | coordinator → participants | `run_id`, `task`, `model_kind`, `protocol` (`fedavg` / `ensemble_merge`), `hyperparams`, `rounds`, `min_participants`, `round_timeout_s`, `trainer_version`, `participants` (node ids, coordinator included) | Creates its `fl_sessions` row (same id as the run, `origin_peer_id` = coordinator) | `run_id` |
| `fl.round.started` | coordinator → participants | `run_id`, `round`, `global_model` (`ModelBlob` or `null`), `deadline` | Ignores it if a later round is known; else starts a `train` job and, when done, emits `fl.update.submitted` | `(run_id, round)` |
| `fl.update.submitted` | participant → coordinator | `run_id`, `round`, `model` (`ModelBlob`), `n_samples`, `metrics` | Stores the update if the round is open; ignores and logs it otherwise | `(run_id, round, origin)` |
| `fl.session.completed` | coordinator → participants | `run_id`, `final_model` (`ModelBlob`), `rounds_done`, `metrics_by_node` | Stores the final model as its own read-only row, then runs `predict` (FL-D13) | `run_id` |
| `fl.session.failed` | coordinator → participants | `run_id`, `reason` (`not_enough_participants`, `not_enough_updates`, `cancelled`, `trainer_error`) | Marks its session failed | `run_id` |

Rules from [events.md](events.md) that apply:

- Emit inside the same transaction as the FL state change; never publish directly.
- A handler that gets invalid data (wrong schema, unknown session, a blob that fails validation) returns a
  **validation error**: the node logs and drops the message. Any other error is retried; after 5 deliveries the
  message goes to `dead_letters`.
- Don't rely on a strict order across aggregates; handlers check round numbers themselves.
- `Emit` only accepts targets that are known, active peers, so a revoked hospital can't be sent anything.

**Size.** Blobs are ≤ 512 KiB, under NATS's default 1 MiB message limit. With the defaults an MLP blob is a
few KB, a 20-tree forest roughly 100–200 KB. The outbox stores `data` as `jsonb`; the stream keeps messages for
30 days.

### 8.4 Transport

No FL-specific transport: the FL domain depends on `domain.Emitter` (implemented by `store.Events`) for
sending, and its `Apply…` functions are registered in `natsio.Handlers` in [cmd/node/main.go](../backend/cmd/node/main.go),
the same way as the workflow handlers on the workflow branch. Unit tests use `outbox.MemoryPublisher`.

### 8.5 Session states

The invitation phase is the run's own status (`pending`, `accepted`, `declined`, `fulfilled`, `expired`).
The FL session starts after it:

Coordinator side (`fl_sessions.status`):

```text
(run pending) --(all answered, or due_at passed)--> accepted >= min_participants ? training : failed(not_enough_participants)
training: round r = 1..N
    waiting_updates --(all submitted, or deadline with >= min_participants)--> aggregating --> (r < N ? next round : completed, then run fulfilled)
    waiting_updates --(deadline, too few updates)--> retry once --> failed(not_enough_updates)
any state --(cancel)--> failed(cancelled)
```

Participant side: the run is `accepted` locally; then `training (round r: training_local → submitted) → completed | failed`.

---

## 9. Synthetic training data

Generated by the Go seed (a new `backend/internal/node/seed/fl.go`, only when `SAGA_DEMO=1`), stored in
`fl_samples`, with a **deterministic random seed per node**, derived from `NODE_ID` the same way as
`seed/surveillance.go`.

**Ground truth shared by all hospitals.** A latent risk
`p = sigmoid(β · f(features) + ε)` with the **same β everywhere**, so there's a common signal to learn.
Vitals are drawn from **overlapping** distributions conditioned on department and age; the label is drawn
from `p`. Target accuracy for one hospital alone: roughly 0.70–0.85 AUC, not 1.0.

**Different patient mix per hospital (non-IID):**

| Node | Rows | Mix | Positive rate |
|---|---|---|---|
| `node-a` (CHU Alger) | 2,000 | adults, cardiology and ICU heavy, older | about 15% |
| `node-b` (CHU Oran) | 1,200 | pediatrics and maternity heavy, younger | about 6% |
| `node-c` (CHU Constantine) | 600 | emergency and surgery, few positives | about 10% |

- 80/20 split into `train` and `holdout` per hospital.
- A **network test set** (about 1,000 rows drawn from all three mixes, same fixed seed at every node, used
  only for evaluation, never for training) shows how well each model generalises.
- **Demo claim to verify in phase 1**: for every hospital, and most visibly for `node-c`, the federated model
  beats the model trained on its data alone on the network test set, for both MLP and random forest. Tune the
  generator until this holds, then freeze its parameters.

The Python simulator (phase 1) must use **the same generator spec**. Write the spec once (β, distributions,
mixes) as a JSON file in the trainer package, and have the Go seed read the same values (copied into a Go
constant table, with a test that both match).

---

## 10. Data model (proposed migration)

A new goose migration numbered **after the last one on `master` when phase 3 starts** (today `00017`, and
`00018` is taken by the workflow branch, so expect `00019`). Never edit committed migrations. Follow
[guides/backend/database.md](../guides/backend/database.md) and ADR-005: `origin_peer_id` NULL = created here,
local `version` for optimistic locking, no cross-node comparisons.

```sql
-- Workflows may request a model training (FL-D16). Same change is needed in the
-- workflow.published event schema and the OpenAPI ResourceType enum.
ALTER TABLE workflows DROP CONSTRAINT workflows_resource_type_check;
ALTER TABLE workflows ADD CONSTRAINT workflows_resource_type_check
    CHECK (resource_type IN ('bed','equipment','blood','pharmacy','records','staff','model'));

-- What each hospital can train: this node's own rows (origin NULL) and rows
-- received in fl.capabilities.published.
CREATE TABLE fl_capabilities (
    id               uuid PRIMARY KEY,
    origin_peer_id   uuid REFERENCES peers(id),
    task             text NOT NULL,
    model_kind       text NOT NULL CHECK (model_kind IN ('mlp','random_forest')),
    trainer_version  text NOT NULL,
    n_samples        integer NOT NULL CHECK (n_samples >= 0),
    published_at     timestamptz NOT NULL
);
CREATE UNIQUE INDEX fl_capabilities_key ON fl_capabilities (coalesce(origin_peer_id, '00000000-0000-0000-0000-000000000000'::uuid), task, model_kind);

-- One training session per training run. id = the workflow run id (same on every node).
-- origin_peer_id NULL: this node coordinates; else the coordinator (received, read-only).
CREATE TABLE fl_sessions (
    id               uuid PRIMARY KEY REFERENCES workflow_runs(id),
    origin_peer_id   uuid REFERENCES peers(id),
    task             text NOT NULL,
    model_kind       text NOT NULL CHECK (model_kind IN ('mlp','random_forest')),
    protocol         text NOT NULL CHECK (protocol IN ('fedavg','ensemble_merge')),
    hyperparams      jsonb NOT NULL DEFAULT '{}',
    rounds           integer NOT NULL CHECK (rounds > 0),
    current_round    integer NOT NULL DEFAULT 0,
    min_participants integer NOT NULL DEFAULT 2,
    round_timeout_s  integer NOT NULL DEFAULT 180,
    round_deadline   timestamptz,
    trainer_version  text NOT NULL,
    status           text NOT NULL CHECK (status IN ('training','completed','failed')),
    failure_reason   text,
    final_model_id   uuid,
    version          bigint NOT NULL DEFAULT 1,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

-- Participants of a session (from the run's counted accepts). Coordinator only.
CREATE TABLE fl_participants (
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    peer_id          uuid NOT NULL REFERENCES peers(id),
    n_samples        integer,
    last_round       integer NOT NULL DEFAULT 0,
    PRIMARY KEY (session_id, peer_id)
);

-- Global model versions (coordinator) and the received final model (participants).
CREATE TABLE fl_models (
    id               uuid PRIMARY KEY,
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    origin_peer_id   uuid REFERENCES peers(id),
    round            integer NOT NULL,
    blob             jsonb NOT NULL,
    metrics          jsonb NOT NULL DEFAULT '{}',
    is_final         boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, round)
);

-- Updates received by the coordinator (own update included, with origin NULL).
-- blob may be cleared after aggregation (minimisation).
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

-- Synthetic training rows of this hospital. Never sent.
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

-- Batch predictions on this hospital's own patients (FL-D13).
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

- Check the real name of the `resource_type` CHECK constraint before writing the `ALTER` (Postgres names it
  `workflows_resource_type_check` by default).
- `fl_sessions.id REFERENCES workflow_runs(id)` works on every node, because `run.created` stores the run with
  the same id at each target.
- `vitals` has no respiratory rate. For predictions, either add it to the seed's vitals, or let the task treat
  a missing `resp_rate` as the middle of its range. Decide in phase 3; the simplest is to add it to the seed.
- Write an audit event for: session started, update received, round aggregated, final model received,
  predictions computed (naming the task, not each patient). The run's own audit (launch, answers, fulfil)
  already exists on the workflow branch.

---

## 11. API, web and compose

### 11.1 HTTP API (proposed; OpenAPI first, then `make gen-openapi` and `make gen-openapi-ts`)

Reused from the workflow branch: launching (`POST /workflows/{id}/runs`), answering
(`POST /requests/{id}/respond`) and the request lists. New:

| Method and path | Purpose |
|---|---|
| `GET /fl/tasks` | Tasks, model kinds, default hyperparameters, and for each the hospitals able to take part (from `fl_capabilities`) |
| `GET /fl/capabilities` | This hospital's and the peers' capabilities |
| `GET /fl/sessions` | List; filters `role` (`coordinator` / `participant`), `status` |
| `GET /fl/sessions/{id}` | Detail: participants, rounds with metrics, jobs, the comparison alone vs federated |
| `POST /fl/sessions/{id}/cancel` | Coordinator cancels |
| `GET /patients/{id}/predictions` | Latest scores for this patient |

- Extend `ResourceType` with `model` (and regenerate).
- Add an `fl` kind to the server-sent `/events` stream so screens refresh live.
- Who may launch and answer: whoever the training definition's executors allow, like any workflow.
- Follow [guides/backend/http-api.md](../guides/backend/http-api.md) and [guides/contracts.md](../guides/contracts.md).

### 11.2 Web

Follow [guides/frontend/feature-modules.md](../guides/frontend/feature-modules.md) and the `saga-ui` skill.

- **In the workflows feature** (workflow branch, `web/src/features/workflows`): resource type `model` in the
  builder and inspector; when the resource type is `model`, the launch dialog offers only targets with a
  matching capability, and shows each one's sample count. Training invitations appear in **Incoming** like any
  request.
- **New feature** `make new-feature NAME=federated`:
  - sessions list;
  - session detail: participants, round progress, a chart of loss and AUC per round, and the comparison "this
    hospital alone" vs "federated", per hospital.
- **Patient record:** a chip "Critical risk 0.82 · federated model, round 10". Alert red only for a high
  score, always with an icon and a label (NFR-INT-003).
- **Seed:** a starter training definition per node (in the workflow seed), e.g. "Federated training: critical
  risk", resource type `model`, resource `critical_risk`, fields `model_kind` (select: `mlp`,
  `random_forest`) and `rounds` (number), with a short demo `response_minutes`.
- All strings in Arabic, French and English ([guides/frontend/i18n.md](../guides/frontend/i18n.md)).

### 11.3 Repo and compose changes

- New top-level area `trainer/` (owner approval): the Python package `saga_trainer`, pinned
  `requirements.txt` (numpy, scipy, scikit-learn, exact versions), `Dockerfile` (python:3.12-slim, user
  65532, no pip at runtime), pytest tests, the simulator `sim/`. Add it to the repo map in
  [AGENTS.md](../AGENTS.md) and to CI and `make check` once approved.
- Makefile (proposed): a target to build the trainer image (also run by the existing build target), one to
  run the trainer tests, one to run the simulator.
- Node Dockerfile: create `/data/fl` owned by `nonroot`, like `/data/files` and `/var/lib/saga/cluster`
  today ([node.Dockerfile](../backend/docker/node.Dockerfile)).
- Compose, per node (shown for `node-a`; keep every existing key of the node service):

```yaml
  docker-proxy-a:
    image: tecnativa/docker-socket-proxy:<pinned-version>   # owner approval
    environment: { CONTAINERS: 1, POST: 1, IMAGES: 0, NETWORKS: 0, VOLUMES: 0, EXEC: 0, INFO: 0 }
    volumes: ["/var/run/docker.sock:/var/run/docker.sock:ro"]
    networks: [hospital-a]                                    # never on a wan_* pair network

  node-a:
    environment:
      # ...existing NODE_ID, DATABASE_URL, NATS_URL, PD_ADDR, TLS_*, ... unchanged
      FL_DOCKER_HOST: tcp://docker-proxy-a:2375
      FL_TRAINER_IMAGE: saga/trainer:dev
      FL_JOBS_VOLUME: saga-fl-jobs-a
      FL_JOBS_DIR: /data/fl
      FL_TRAINER_TIMEOUT: 5m
    volumes: [files-a:/data/files, certs-a:/certs:ro, nats-users-a:/nats-users, cluster-a:/var/lib/saga/cluster, fl-jobs-a:/data/fl]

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
- **Sender identity is verified by the mesh**: each peer connects with its certificate mapped to its own NATS
  user (`verify_and_map`), membership and revocation follow PD (ADR-006), and `Emit` only targets active
  peers. The coordinator also accepts updates only from the session's participants.
- Every session start, update, round and prediction batch is audited; the run carries its legal basis.

**Accepted loopholes (hackathon), to state honestly in the solution document:**

| Loophole | Mitigation later |
|---|---|
| Weights can leak information about training rows (membership inference, inversion) | Turn on clipping + noise with a proper privacy budget; secure aggregation |
| Tree thresholds and leaf statistics reveal more than averaged weights | Coarser quanta, larger `min_samples_leaf`, or drop trees for sensitive tasks |
| A malicious hospital can poison the model | Robust aggregation (coordinate-wise median, trimmed mean); drop trees that hurt the coordinator's holdout |
| The coordinator sees each participant's individual update | Secure aggregation |
| No coordinator failover; the session pauses | Hand over coordination to another participant |
| Docker socket proxy still lets the node create any container | Production: a dedicated runner service, or the subprocess runner |
| Synthetic data only; no clinical validation | Out of scope |

---

## 13. Draft texts for the PRD and ADR

**D-27 (PRD decision log, `saga-docs`):** "Hospitals may train shared prediction models by federated learning,
launched as a workflow request that targeted hospitals accept or decline. Patient data never leaves a
hospital; only model parameters travel, and training runs on each hospital's node. Revises NG-08 for
federated training only; sending patient data to an external AI service stays forbidden (C-01, C-03,
NFR-PRIV-002)."

**New requirement area `FED` (draft):**

- **FR-FED-001 [S]** The system shall publish, per hospital, the tasks and model kinds it can train, its trainer version and its sample count.
- **FR-FED-002 [S]** The system shall let an authorised user launch a training workflow for a task and model kind, targeting only hospitals able to take part.
- **FR-FED-003 [S]** WHEN a hospital is invited, an authorised user shall accept or decline; declining requires a reason.
- **FR-FED-004 [S]** The system shall train on each participant's own data on its own node; no patient row shall leave the hospital.
- **FR-FED-005 [S]** The coordinator alone shall produce the global model versions; participants shall store the final model they receive as read-only.
- **FR-FED-006 [S]** The system shall keep training when a participant is offline for a round, and let it rejoin when it returns.
- **FR-FED-007 [S]** The system shall show, per session, participants, round progress and each hospital's metrics alone vs federated.
- **FR-FED-008 [S]** The system shall compute predictions locally with the final model and show them with the model and round used.
- **FR-FED-009 [M]** The system shall audit every session start, update, aggregation and prediction batch.
- **FR-FED-010 [M]** The system shall reject a received model that doesn't match the task's format and size limits.

**ADR-008 (`docs/adr/`, from the template):** "Federated training with a Python trainer container started per
job". Context: sections 1–3. Decision: FL-D5 to FL-D9, FL-D16 and FL-D17. Consequences: Python enters the
repo; Docker socket access through a proxy; trainer contract independent of the runner; the workflow resource
types gain `model`; fallback is the subprocess runner.

---

## 14. Implementation plan

Each phase is one issue and one branch (`feat/<issue>-<slug>`). Phases 1, 2 and 3 can run in parallel once
the contracts in section 8 are agreed.

| Phase | Scope | Depends on | Done when |
|---|---|---|---|
| **0. Approvals and docs** | Owner approvals (3.2); ADR-008; D-27 and `FED` in the PRD | — | Approvals recorded in section 16 |
| **1. Trainer (Python)** | `trainer/` package with the five commands, JSON blobs, validation, MLP FedAvg, forest merge; pytest; **simulator**: generate the 3 hospital datasets from the shared spec, run local-only vs federated for both models, print the comparison | 0, contract 8.1 | Tests pass; the simulator shows federated > local-only on the network test set for all 3 hospitals and both models; generator spec frozen |
| **2. Docker runner** | `fl/runner` (Engine API over `net/http`, limits, cleanup), compose proxy and volume, node Dockerfile `/data/fl`, trainer image build target | 0, contract 8.1 | Integration test: the node runs `info` and `train` on a tiny CSV through the proxy; container removed afterwards; timeout path tested with a fake Docker API (`httptest`) |
| **3. Data** | Migration (section 10) including the `model` resource type in DB, event schema and OpenAPI; sqlc queries; seed of `fl_samples` per node from the frozen spec; task registry in Go; CSV extraction; prediction feature extraction | 1 (frozen spec), **workflow branch merged** (for the migration order and the resource type) | Each node seeds its own different dataset; the extracted CSV matches the Python simulator's for the same node |
| **4. FL engine** | `fl` domain: the loop (FL-D18), state machine (8.5), round rules (6.3), `Apply…` handlers, idempotency, audit; tested in-process with three fake nodes over `outbox.MemoryPublisher` | 2, 3 | Table-driven tests: happy path, decline with reason, participant late for a round, duplicate update, too few participants, coordinator cancel |
| **5. Events and wiring** | Register the `fl.*` types and schemas, `natsio.Handlers` in `cmd/node`, capabilities broadcast at start-up, starter training definition in the seed | 4 | On the 3-node compose stack a session completes end to end; `make partition H=c` during a round, then `make heal H=c`: the session still completes, no duplicate update is applied |
| **6. HTTP API** | OpenAPI (11.1), generated code, handlers, SSE `fl` events | 4, D-27 | Endpoints tested; contract regenerated for web |
| **7. Web** | Workflows changes and the `federated` feature (11.2) | 6 | Launch with filtered targets, accept or decline in Incoming, live rounds, comparison chart, in three languages |
| **8. Predictions** | Batch `predict` on completion, `fl_predictions`, patient record chip, audit | 5, 6 | The chip shows a score from the federated model; the audit lists the prediction batch |
| **9. Demo hardening** | Demo script (section 15) rehearsed twice; README section | all | Two clean rehearsals |

Compared with the 2026-12-11 plan, the old "transport" phase disappeared (the mesh exists) and invitations
moved onto workflow runs, so phase 5 is mostly registration and wiring.

Suggested split for a team of four:

| Person | Lane |
|---|---|
| 1 | Phase 1 (trainer, simulator) |
| 2 | Phase 2 (runner, compose), then phase 5 |
| 3 | Phase 3 (data), then phase 4 |
| 4 | Phase 6 contract draft, then phase 7 (web, with the workflows author); phase 8 with person 3 |

**Testing:**

- **Python:**
  - averaging identical models returns the same model;
  - the average is weighted by `n_samples`;
  - merging N forests of K trees gives N·K trees (capped);
  - a blob with a wrong feature list is rejected;
  - no `pickle` import anywhere (a test greps for it).
- **Go:**
  - runner against a fake Engine API;
  - engine state machine tables;
  - idempotency on every natural key;
  - blob size limit;
  - `TestDataSchemas` covers the new types.
- **System:** the phase 5 partition drill (chaos test next to `backend/test/chaos/mesh_test.go`).

---

## 15. Demo script (target)

1. At CHU Alger, open Workflows: the starter "Federated training: critical risk" definition, published to the
   network. Launch it with `model_kind = mlp`: the dialog offers only Oran and Constantine (they have the
   capability), with their sample counts.
2. At Oran, the invitation is in **Incoming**: accept. At Constantine: decline with a reason once, to show the
   rule; then launch a second run where it accepts.
3. Watch the rounds advance live; cut Constantine with `make partition H=c` during round 3; the round closes
   without it; `make heal H=c`; the queued messages arrive and it rejoins at the current round.
4. Show the comparison: Constantine alone vs federated on the network test set.
5. Run a random forest session: one round, merged forest, the same comparison.
6. Open a patient record at Constantine: the critical-risk chip from the federated model.
7. Open the audit log and the Outgoing run (now fulfilled): launch, answers, rounds, prediction batch. Point
   out that no patient row left any hospital.

---

## 16. Implementation status

| Item | Status | Notes |
|---|---|---|
| Messaging between nodes (outbox, relay, mesh, inbox) | **Available** on `master` | #24, #28 |
| Membership from PD | **Available** on `master` | #29, #30, #33 |
| Workflow definitions and runs between nodes | **On branch** `feat/workflows-network-requests` | Merge needed before phase 3 |
| Owner approval: Python and `trainer/` | Pending | |
| Owner approval: trainer image | Pending | |
| Owner approval: socket proxy image and Docker socket access | Pending | If refused: subprocess runner (section 2.1) |
| Agreement to add `model` to workflow resource types | Pending | Owner and workflows author |
| D-27 and `FED` in the PRD | Pending | `saga-docs` |
| ADR-008 | Pending | Check the next free ADR number first |
| Phase 1 Trainer | Not started | |
| Phase 2 Docker runner | Not started | |
| Phase 3 Data | Not started | |
| Phase 4 FL engine | Not started | |
| Phase 5 Events and wiring | Not started | |
| Phase 6 HTTP API | Not started | |
| Phase 7 Web | Not started | |
| Phase 8 Predictions | Not started | |
| Phase 9 Demo hardening | Not started | |

## 17. Open questions

1. When will `feat/workflows-network-requests` be merged? If it slips, FL can still do phases 1, 2 and 4
   (against fakes); phase 3 waits for its migration number.
2. Does the trainer go in a top-level `trainer/` or under `backend/`? (Proposed: top level; `backend/` is Go
   only.)
3. Respiratory rate: add it to the seed vitals, or treat it as missing for predictions?
4. Should participants keep the intermediate global models, or only the final one? (Proposed: final only.)
5. Should a node that receives a `model` run without the matching capability decline automatically with a
   reason, or leave it to staff? (Proposed: staff for now; the launch dialog already filters.)

## 18. Revision history

| Date | Change |
|---|---|
| 2026-12-11 | First version: FL as a workflow, Python trainer container, MLP FedAvg and random forest merge, own invitation flow, transport options A (outbox) or B (NATS shortcut) |
| 2026-12-12 | Revised after `master` `72a0ffa` and branch `feat/workflows-network-requests`. **Transport:** the outbox, relay, direct NATS mesh, inbox and PD membership are built, so FL uses them (FL-D17) and the NATS shortcut and manual re-sends are gone. **Invitations:** reuse workflow runs (`run.created`, `run.answered`, `run.fulfilled`), session id = run id (FL-D16), FL engine runs its own loop (FL-D18). **Capabilities:** broadcast event (FL-D19). **ADR-005 alignment:** no replicas, `origin_peer_id`, node ids `node-a/b/c`, `NODE_ID`. **Numbering:** FL ADR becomes ADR-008, migration expected `00019`. **New prerequisites:** workflow branch merged, `model` resource type. The old transport phase is removed |
