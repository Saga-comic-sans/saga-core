# Outbreak surveillance (design)

> **Status.** Detection, alerts, API and screens are **built and local to each hospital**. **No
> communication between hospitals happens yet**: alerts are not sent to other hospitals and none are
> received. The sending side is behind one interface (`surveillance.Network`), wired today to
> `LocalOnly`, which sends nothing. Section 6 says what to do once NATS messaging lands (plan B).

## 1. What it does

Each hospital node watches its own admissions for an unusual rise in a group of diagnoses (a
syndrome), raises an **outbreak alert** when one appears, and shows it on the Surveillance page, in the
nav badge and as a red ring on the network map. Product anchor: **FR-PUB-001** (urgent alerts above
thresholds).

It is **statistical surveillance, not AI**: it counts admissions and compares them with a threshold,
the same arithmetic an epidemiology unit (SEMEP) does by hand. There is no trained model, nothing leaves
the node, and no external tool is involved, so it is outside non-goal NG-08 ("AI features on patient
data"). Keep the words "AI" and "model" out of the UI and docs for this feature.

## 2. Detector

| Item | Value |
|---|---|
| Unit | 24 h windows ending now (window 0 = the last 24 h), on `patients.admitted_at` of this hospital's own patients (`home_peer_id` = self; replicas are not counted) |
| Syndromes (ICD-10 on `diagnosis_code`) | respiratory J00–J22, U07 · gastrointestinal A00–A09 · fever_sepsis A40–A41, R50 · rash B01, B05–B06, B09 · neurological A39, A87, G00–G03 |
| Method | CDC EARS C2: baseline = mean of the 7 windows before a 2-window guard |
| Spread | max(baseline standard deviation, √mean, 1), so sparse or flat baselines do not alert on noise |
| Score | (observed − expected) / spread |
| Alert | score ≥ 3 **and** observed ≥ 5 · severity `high` at score ≥ 5, else `moderate` |
| Resolve | a live alert resolves automatically when the score drops below 2 |
| Schedule | every `SURVEILLANCE_INTERVAL` (default 15m, 0 = off) and on **Scan now** (`POST /surveillance/scan`) |

Code: `backend/internal/node/domain/surveillance` (`syndromes.go`, `detector.go`, `surveillance.go`).

## 3. Alerts

Table `surveillance_alerts` (migration `00010_surveillance.sql`). One row per rise; at most one live
(open or acknowledged) alert per hospital and syndrome.

- Lifecycle: `open` → `acknowledged` (a member) → `resolved` (detector) or `dismissed` (a member).
  A dismissed syndrome does not reopen for 24 h.
- **Single writer**: `home_peer_id` is the hospital that raised it. Only it changes the alert; the API
  answers 400 for a replica. Every change bumps `version` (`If-Match` on PATCH).
- Every change writes an `audit_events` row (the system for detector changes, the member otherwise).
- Holds counts only: observed, expected, score, peak. Never patient rows or ids.
- `broadcast_at` is NULL until the alert is sent to other hospitals (always NULL today); the API
  exposes it as `sharedAt` and the UI shows "Not shared".

## 4. API and screens

API: `GET /surveillance/alerts`, `PATCH /surveillance/alerts/{id}`, `GET /surveillance/signals`,
`POST /surveillance/scan` ([api.md § 11](api.md#11-surveillance), `backend/api/openapi.yaml`).

Web (`web/src/features/surveillance`, route `/surveillance`, shortcut `G O`):

- alert list (live / all) with acknowledge and dismiss;
- one trend chart per syndrome (21 days, alert threshold dashed);
- a notice that alerts stay on this node;
- nav badge with the number of live alerts;
- network map: red pulsing ring and warning label on every hospital with a live alert.

There is **no live event stream**: the views poll every 60 s. The network page still reads the legacy
mock hospital list; the map matches alerts to hospitals by node id (`hospital.node`).

## 5. Demo data

`node seed` (SAGA_DEMO=1) adds `seed/surveillance.go`: 21 days of synthetic admissions per hospital for
the watched syndromes (about 150–200 extra patients, MRNs `0050-*`, mostly discharged), on top of the
mock patients, with a different mix and patient wilayas per hospital:

| Node | Story | Respiratory, last 24 h (example) |
|---|---|---|
| `hospital_a` (CHU Alger) | quiet | 6 vs 4.9 expected, normal |
| `hospital_b` (CHU Oran) | strong influenza-like outbreak over 4 days | 25 vs 5.1, score 8.8, **high** |
| `hospital_c` (CHU Constantine) | smaller outbreak over 3 days | 15 vs 5.1, score 4.3, **moderate** |

`TestAdmissionHistoryDemo` checks this story at every hour of the day. Alerts appear after the first
scan (at start-up, then on the timer) or with **Scan now**.

## 6. Connecting the hospitals (plan B, not built)

The team plans the temporary NATS shortcut first (publish on the node's NATS connection), then the
outbox/inbox. Steps, in order:

1. **Send.** Implement `surveillance.Network` (`Publish(ctx, alerts)`) in a new package (for example
   `internal/node/surveillance/natsnet`, outside `domain`). Publish each alert as a SAGA event:
   `aggregate = "surveillance_alert"`, `aggregate_id = alert id`, `type = "surveillance.alert_changed"`,
   `version`, `origin` = this node id, `data` = the alert **with the hospital's node id** (peer UUIDs
   differ between nodes, node ids do not). Replace `surveillance.LocalOnly{}` in `cmd/node/main.go`.
   `Publish` must not block on the WAN.
2. **Mark it shared.** After a successful publish, set `broadcast_at` (a new store method). The UI then
   shows "Shared with the network".
3. **Re-send.** Core NATS drops messages for an offline peer, so re-publish every live alert on each
   scan tick. Receivers are idempotent, so repeats are harmless.
4. **Receive.** Subscribe, map `origin` node id → local `peers.id`, and upsert the replica by `id`,
   keeping it only if `version` is newer (single writer: never overwrite with an older version), with
   `last_synced_at = now`. Never let a replica be changed locally: `SetStatus` already refuses it.
   Replicas then appear in `GET /surveillance/alerts` (`isLocal: false`), the nav badge and the map
   with no UI change.
5. **Later, outbox/inbox.** Write the `outbox` row in the same transaction as the alert change and
   apply incoming events through `inbox`; then drop steps 1 and 3.

Possible next step once alerts travel: a **regional cluster**. Each node checks whether 2 or more
nearby hospitals have a live alert for the same syndrome. Every node computes this from what it holds,
with no central server.

## 7. Limits

- Daily windows on admission time only; no seasonality or day-of-week adjustment.
- One stay per patient (`patients.admitted_at`); readmissions are not counted twice.
- Classification uses the first diagnosis code; free-text reasons are ignored.
- No wilaya-level alerts yet (patient wilayas are stored, so a per-wilaya split is possible).
- No escalation to the DSP/SEMEP `report:alert` workflow yet (the workflow backend is not built).
