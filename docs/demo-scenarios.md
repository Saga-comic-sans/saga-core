# Demo and chaos scenarios

The public demo on one VPS: four hospitals, each an isolated Incus container
with its own Docker stack, reachable from the internet; every byte between
hospitals goes through that hospital's tunnel (its "uplink"). Chaos is driven
with [Pumba](https://github.com/alexei-led/pumba) inside each hospital
container. Deployment: `deploy/vps/` (to be written).

> **Status.** Planned. Scenarios marked *needs* depend on work not built yet:
> the NATS certificate-name fix and the VPS kit (all scenarios), the status
> page, onboarding (scenario 1). Everything else exercises features already
> in `master` and covered by the chaos suite.

## Cast

| Hospital | City | PD role | Console (internet) | Local door |
|---|---|---|---|---|
| node-a | Algiers | voter | `http://node-a.<ip>.sslip.io` | `http://<ip>:3001` |
| node-b | Oran | voter | `http://node-b.<ip>.sslip.io` | `http://<ip>:3002` |
| node-c | Constantine | voter | `http://node-c.<ip>.sslip.io` | `http://<ip>:3003` |
| node-d | Annaba | learner (joins live) | `http://node-d.<ip>.sslip.io` | `http://<ip>:3004` |

- **Console** goes through the hospital's uplink (what other hospitals and the
  internet see). **Local door** is a direct port: staff inside the hospital.
- **Status page** (`http://status.<ip>.sslip.io`, *needs*): per hospital, PD
  role, leader, voters and learners, `cluster.source` (`pd`/`cache`), pending
  messages per peer, backup queue and lag, retention alerts.
- Before each session: an Incus snapshot of every hospital, so any act can be
  rolled back.

Pumba runs inside a hospital container against its Docker; names below are the
containers of that hospital's stack (`uplink` = its ngrok client).

## Acts

Each act: the action, what the audience sees, and the check that makes it a
pass.

### 1. A new hospital joins (onboarding, PKI, PD) *needs onboarding*

1. Inside `hosp-d`: `pki.sh node-csr node-d`; the operator reads the
   fingerprint; on the admin laptop `sign-node node-d … --seeds-from` the
   first PD; bundle copied back; `node-install`, `issue`.
2. `docker compose up -d` in `hosp-d`; the onboarding wizard asks name, city,
   location.
3. **See:** node-d appears on the maps of a, b and c within seconds; status
   page shows it as a learner; a ping from node-a reaches node-d.
4. **Check:** PD `/members` lists node-d `approved`; every node has a
   `to-node-d` consumer; no container on a, b or c restarted.

### 2. Identity: only certified hospitals talk

1. Connect to node-a's NATS tunnel with a certificate from a different root,
   and with node-b's certificate trying to read node-c's consumer.
2. **See:** both refused (TLS error / permission violation in the logs).
3. **Check:** `TestNoClientCert`, `TestPeerPermissions` assertions hold
   against the deployed stack.

### 3. Oran loses its internet (offline-first)

1. `pumba netem --duration 5m loss --percent 100 uplink` in `hosp-b`.
2. **See:** Algiers' and Constantine's consoles show Oran offline; sends to
   Oran pile up (status page). Oran's **local door** keeps working: a doctor
   admits a patient and edits a record.
3. Heal (wait out the duration or stop Pumba).
4. **See:** queued messages delivered; Oran back online on every map.
5. **Check:** each queued ping/event processed exactly once (`inbox`
   counts); nothing in `dead_letters`; Oran's new rows present.

### 4. Bad network: slow, lossy, corrupted

1. `pumba netem --duration 3m delay --time 800 --jitter 300 uplink` on two
   hospitals; then `loss --percent 20`; then `corrupt --percent 5`.
2. **See:** everything still works, just slower; the PD leader does not
   flap.
3. **Check:** Raft term stable (status page); no corrupted data accepted
   (mTLS drops damaged records); pings delivered once.

### 5. The PD leader dies

1. Find the leader on the status page; `pumba kill --signal SIGKILL pd` in
   that hospital.
2. **See:** a new leader within seconds; consoles unaffected.
3. **Check:** a config write made just before the kill is still there; the
   killed PD restarts and catches up.

### 6. Two PD voters lost for good (quorum loss)

1. Stop and delete the PD containers and data of two voters.
2. **See:** status page flips those hospitals to `cluster.source = cache`;
   messages keep flowing between all four hospitals (node-d included).
3. `pd recover` on the surviving voter; the two rejoin with empty data and are
   promoted back.
4. **Check:** members and revocations unchanged; 3 voters again; no message
   lost during the outage.

### 7. A hospital's database freezes

1. `pumba pause --duration 60s postgres` in `hosp-c`.
2. **See:** Constantine's console errors for a minute, others unaffected.
3. **Check:** after resume, its outbox drains (`outbox.unpublished` → 0) and
   WAL archiving catches up (`pg_stat_archiver.failed_count` unchanged).

### 8. Backups: encrypted, signed, everywhere

1. Show a WAL file of Algiers on one of its replicas: starts with
   `age-encryption.org/v1`, no readable text; its `.sig.json` names node-a.
2. `pumba kill backup` on one replica, write data on Algiers, restart the
   agent.
3. **See:** Algiers keeps archiving locally (lag rises on that replica only),
   then the replica catches up in order.
4. **Check:** backup `/healthz` lag 0; `pg_stat_archiver.failed_count`
   unchanged while the replica was down.

### 9. Oran burns down (destroy and recover)

1. Write known rows on Oran; wait until its backups are safe.
2. `incus delete --force hosp-b`.
3. **See:** Oran disappears from the internet; others show it down and keep
   its messages; send a few pings to Oran meanwhile.
4. Recover: `revoke-intermediate` from the admin laptop; new `hosp-b`;
   `node-csr` → `sign-node` (same id, same age key) → `node-install`,
   `issue`; `recover.sh node-b` with the age key piped from the laptop.
5. **See:** Oran's PD rejoins first, then its database comes back from its
   replicas; console back online; the pings sent while it was gone arrive.
6. **Check:** row count and checksum equal; restore report (base, last WAL,
   last transaction time, rejected files); old certificate refused.

### 10. A hospital leaves (decommission)

1. `POST /members/node-d/decommission {"new_owner":"node-a"}`.
2. **See:** node-d removed from every map; its records' ownership moves to
   Algiers.
3. **Check:** revoked everywhere; `ownership_transfers` has exactly one row on
   each node; every owner back to 2 backup copies with no lag.

### 11. Messages about to expire (optional, short retention)

Only with a demo stack started with `STREAM_MAX_AGE` of a few minutes: cut a
hospital longer than 80 % of it; the status page shows the retention alert;
after expiry the sender lists the send in `outbox_expired`.

## Running order

About 45 minutes: 1 → 2 → 3 → 4 → 5 → 8 → 7 → 6 → 9 → 10. Acts 3 and 9 are the
headline: one shows offline-first, the other shows full recovery. Each act
starts from a healthy stack (status page all green) and the snapshot from the
start of the session is the fallback if an act goes wrong.
