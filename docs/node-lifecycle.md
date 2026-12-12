# Node lifecycle

This document describes how a saga node starts the cluster, joins it,
restarts and is removed. Identities are in [pki-and-mtls.md](pki-and-mtls.md),
PD in [service-discovery.md](service-discovery.md), and network layers in
[networking.md](networking.md).

> **Status.** Implemented for PD (#29): the startup decision, `PD_BOOTSTRAP`,
> join through seeds with auto-approval, learners and voters, leases, the
> revocation list, decommission and admin certificates. **Planned:** nodes
> acting on PD (consumers and NATS permissions per member, PD-3 #30) and
> applying ownership transfers to business tables.

## Startup decision

PD decides how to start, in this order (`internal/pd/server`):

| Condition | Start |
|---|---|
| Raft state (a WAL) in `PD_DATA_DIR` | Existing member: restart from the saved state. Seeds and `PD_BOOTSTRAP` are ignored |
| `PD_BOOTSTRAP=true` and no seeds | New cluster with this node as the only voter |
| `PD_BOOTSTRAP=true` and seeds configured | Refused: the operator asked for both a new cluster and an existing one |
| Seeds configured | `Join` the first seed that answers, then start as a learner |
| Nothing | Refused: nothing to join |

Seeds come from `PD_SEEDS` (comma separated) or, when it is empty, from the
`seeds.json` file of the admission bundle (`PD_SEEDS_FILE`). Each seed is
`pd.<node>.saga:<port>` or `<node>=<host:port>`. The join loop tries every
seed, backs off from 0.5 s to 5 s, and gives up after `PD_JOIN_TIMEOUT`
(default 2 min). A refused join (`PermissionDenied`) stops at once.

## First node (bootstrap)

- The first node starts PD with `PD_BOOTSTRAP=true`. PD creates a new Raft
  cluster with itself as the only voter.
- Bootstrap is **off by default**. A node started without it never creates a
  cluster on its own.
- **Split brain.** Two nodes that both bootstrap create two separate clusters
  that never merge, each with its own leader. Nothing can detect this from
  inside one cluster, so it is prevented by configuration: exactly one node
  ever sets `PD_BOOTSTRAP=true`, and PD refuses to bootstrap when seeds are
  configured. The flag only matters on a first start; once the WAL exists it
  is ignored.

## Growing the cluster

```mermaid
flowchart LR
    S1["1 node<br/>node-1 voter"] --> S2["2 nodes<br/>node-1 voter<br/>node-2 learner"]
    S2 --> S3["3 nodes<br/>node-3 joins as learner"]
    S3 --> S4["promote node-2 and node-3 together<br/>3 voters"]
    S4 --> S5["more nodes join as learners<br/>optionally 5 voters"]
```

Every node joins as a **learner**. An admin promotes learners to voters:

```
POST https://pd.<node>.saga:7443/members/node-2/promote?with=node-3
```

The voter count after a change must be **3 or 5**: even counts and more than
5 are refused, and 2 is never reached (see
[service-discovery.md](service-discovery.md#pd)). Going from 1 to 3 therefore
promotes two learners in one Raft configuration change (`?with=`), which Raft
applies through a joint configuration. `demote` works the same way in
reverse (5 → 3).

Voting affects PD metadata only. Learners and voters sync data in exactly the
same way.

## Joining a new node (node-4): auto-approval

```mermaid
sequenceDiagram
    participant ADM as Admin (offline root)
    participant N4 as node-4 PD
    participant SEED as Seed member PD
    participant L as PD leader

    N4->>ADM: Intermediate CSR
    ADM->>N4: Admission bundle (ca.crt, root.crt, seeds.json)<br/>signing = approval
    N4->>N4: Startup decision: no Raft state, no bootstrap flag
    N4->>SEED: Join (mTLS, pd certificate)
    SEED->>L: Forward Join + node-4 certificate chain
    L->>L: Verify chain to root, expiry,<br/>revocation, SPIFFE ID = node ID
    alt valid
        L->>L: Raft conf change: add node-4 as learner,<br/>record status approved
        L->>SEED: Members
        SEED->>N4: Members
        L->>N4: Log or snapshot of the metadata
        N4->>N4: Renew lease every 10 s
    else invalid
        L->>SEED: PermissionDenied
        SEED->>N4: PermissionDenied
    end
```

1. **Identity (offline, manual).** node-4 generates its intermediate key pair
   and a CSR. An admin signs it with the root key
   ([pki-and-mtls.md](pki-and-mtls.md#issuing-flow)). **Signing is the
   approval to join.** With `--seeds-from http://<a running PD>:7080`
   (or `--seeds a,b,c`), `pki.sh sign-node` writes the current members into
   `seeds.json` in the bundle; `node-install` installs it next to `ca.crt`.
2. **Reachability.** node-4's gRPC, NATS and PD ports are reachable by the
   other nodes ([networking.md](networking.md)). Skipped in Docker Compose.
3. **Join.** node-4 calls `PDService.Join` on a seed with its `pd`
   certificate: node id, PD, gRPC, NATS and backup addresses, and its profile
   (name, city, coordinates). A seed that is not the leader forwards the
   request to the leader together with node-4's certificate chain. Only a
   member PD may forward.
4. **Auto-approval.** The leader verifies the chain itself; it does not trust
   the seed's judgment:
   - the chain verifies up to the root and nothing is expired;
   - the leaf is a `pd` certificate whose SPIFFE ID is
     `spiffe://saga/<node-id>/pd` for the node id in the request;
   - the intermediate's fingerprint is not on the revocation list.

   If every check passes, the leader proposes one Raft configuration change
   that adds node-4 as a learner and writes its member record (status
   `approved`, intermediate fingerprint, addresses, profile, a first lease).
   The response lists the members. A second join of an approved member
   returns the members without a new change, so retries are safe.
5. **Catch-up.** node-4 starts Raft with empty storage and receives the log
   or a snapshot from the leader.

node-4's local stack (backend, Postgres, NATS, web) works before it joins.
Joining only enables sync with other nodes.

## Profiles

A node's profile (name, city, latitude, longitude) is set at join from
`PD_PROFILE_*`. Afterwards only the node itself can change it:
`PDService.UpdateProfile` refuses a caller whose certificate names another
node.

## Leases

Each PD proposes `renew_lease` for its own node every `PD_LEASE_INTERVAL`
(10 s), which sets the lease to now + `PD_LEASE_TTL` (30 s). A lease never
moves backwards. A member whose lease has expired is shown as `down` in
`/members` and `PDService.Members`; its record, voter role and Raft
membership are kept. When the node comes back, the next renewal marks it up
again; it does not join again. Renewals are ordinary Raft entries, so they are
compacted away by snapshots.

## Restart

A restarting PD finds its WAL and restarts from it; it sends no join and does
not read the seeds. Its last known peer addresses are kept in
`PD_DATA_DIR/peers.json`, so a node that stopped right after joining (before
it applied any entry) can still answer the leader.

## Revocation

`POST /members/{id}/revoke` (admin certificate) proposes one `revoke`
command: the node's intermediate fingerprint goes on the revocation list and
its record becomes `revoked`. Every PD then refuses the node's certificates in
the TLS handshake (`mtls.WithRevocation` backed by the local PD state), so its
Raft streams, admin calls and join attempts fail.

## Re-admission after a node is destroyed

`POST /members/{id}/revoke-intermediate` revokes only the node's current
intermediate; the member stays approved. A PD that later joins under the same
node id with a new, unrevoked intermediate is re-admitted: the leader removes
it from the Raft configuration and adds it back as a learner (the member is
never marked removed), so its empty log starts fresh; the re-admitted PD
restarts its Raft instance once after applying its own re-addition, because
etcd raft stops accepting proposals from a node that applied its own removal.
The full recovery sequence is in [recovery.md](recovery.md).

## Decommission

```
POST /members/{id}/decommission   {"new_owner": "node-a"}
```

1. One Raft command `decommission`: the intermediate is revoked, the record
   becomes `removed`, and an ownership transfer `{from, to, index}` is
   recorded for the node's data. Applying the transfer to business tables is
   not part of PD.
2. One Raft configuration change removes the node. If it was a voter, the same
   change promotes the first live learner, so the voter count stays the same.
   When there is no live learner the request is refused before anything
   changes.

## Admin endpoints

All mutating endpoints are on the admin listener (`PD_ADMIN_ADDR`, `:7443`),
HTTPS with a client certificate `spiffe://saga/admin/<name>` signed directly
by the root (`pki.sh new-admin <name>`). Node certificates are refused in the
handshake.

| Endpoint | Does |
|---|---|
| `POST /members/{id}/promote[?with=a,b]` | Learners → voters; result must be 3 or 5 voters |
| `POST /members/{id}/demote[?with=a,b]` | Voters → learners; result must be 3 or 5 voters |
| `POST /members/{id}/revoke` | Revocation list + status `revoked` |
| `POST /members/{id}/decommission` | Revoke, record ownership transfer, remove from Raft, replace the voter |

Each call first does a linearizable read, so it decides on the latest state,
and answers with the member list.

## Future (Planned)

- explicit admin approval, or 2-of-N approval by existing members;
- seeds from DNS (`_pd._tcp`).
