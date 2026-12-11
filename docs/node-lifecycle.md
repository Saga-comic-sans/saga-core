# Node lifecycle

This document describes how a saga node starts the cluster, joins it,
restarts and is removed. Identities are in [pki-and-mtls.md](pki-and-mtls.md),
PD in [service-discovery.md](service-discovery.md), and network layers in
[networking.md](networking.md).

> **Status: Planned.** None of this is built: there is no `PD_BOOTSTRAP` flag,
> no `Join` call, no provisioning bundle and no revocation list. Today each PD
> is a stub with a health endpoint.

## First node (bootstrap)

- The first node starts PD with `PD_BOOTSTRAP=true`. PD creates a new Raft
  cluster with itself as the only voter.
- Exactly one node ever bootstraps. If two nodes bootstrap, they create two
  separate clusters that never merge.
- Bootstrap is therefore an explicit flag, **off by default**. A node started
  without it never creates a cluster on its own.

## Growing the cluster

```mermaid
flowchart LR
    S1["1 node<br/>node-1 voter"] --> S2["2 nodes<br/>node-1 voter<br/>node-2 learner"]
    S2 --> S3["3 nodes<br/>node-3 joins as learner"]
    S3 --> S4["promote node-2, node-3<br/>3 voters"]
    S4 --> S5["more nodes join as learners<br/>optionally up to 5 voters"]
```

1. The second node joins as a **learner**. It is not promoted: 2 voters
   reduce availability (see
   [service-discovery.md](service-discovery.md#pd-planned)).
2. The third node joins as a learner. Then nodes 2 and 3 are promoted, giving
   3 voters.
3. Further nodes join as learners. Optionally, voters are promoted up to 5.

Voting affects PD metadata only. Learners and voters sync data in exactly the
same way.

## Joining a new node (node-4): auto-approval

```mermaid
sequenceDiagram
    participant ADM as Admin (offline root)
    participant N4 as node-4 PD
    participant SEED as Seed member PD
    participant L as PD leader
    participant M as Existing nodes

    N4->>ADM: Intermediate CSR
    ADM->>N4: Intermediate cert (signing = approval)
    ADM->>N4: Provisioning bundle (root cert, intermediate cert, seeds)
    N4->>N4: Startup decision: no Raft state, no bootstrap flag
    N4->>SEED: Join (mTLS)
    SEED->>L: Forward Join + node-4 certificate chain
    L->>L: Verify chain to root, expiry,<br/>revocation, name = node ID
    alt valid
        L->>L: Add node-4 as learner,<br/>write record status approved
        L->>N4: Snapshot of cluster metadata
        M->>M: See node-4 in PD:<br/>create consumers, permissions
        N4->>N4: Create consumers, permissions,<br/>start renewing lease
    else invalid
        L->>SEED: Reject
        SEED->>N4: Reject
    end
```

1. **Identity (offline, manual).** node-4 generates its intermediate key pair
   and a CSR. An admin signs the CSR with the root key
   ([pki-and-mtls.md](pki-and-mtls.md#issuing-flow)). **Signing is the
   approval to join.**
2. **Provisioning bundle (Planned).** The admin generates a signed bundle
   containing the root certificate, node-4's intermediate certificate, and a
   seed list exported from the live cluster's current PD members.
3. **Reachability.** node-4's gRPC, NATS and PD ports are reachable by the
   other nodes, and firewall allowlists are updated
   ([networking.md](networking.md)). Skipped in Docker Compose.
4. **Startup decision.** PD on node-4 decides how to start:
   - Raft state exists in the PD data directory → it is an existing member;
     restart with the saved state.
   - `PD_BOOTSTRAP=true` → create a new cluster (first node only).
   - Otherwise → read the seeds and call `Join` on the first seed that answers.
5. **Join.** The seed receives the request over mTLS and forwards it, with
   node-4's certificate chain, to the leader.
6. **Auto-approval.** The leader verifies the chain itself; it does not trust
   the seed's judgment. It checks:
   - the chain is valid up to the root;
   - no certificate is expired;
   - the intermediate is not revoked;
   - the certificate name matches the claimed node ID.

   Approval is based on certificates only; the join request is just the
   delivery mechanism. If every check passes, the leader adds node-4 as a
   learner and writes its record with status `approved`. Otherwise the join is
   rejected.
7. **Catch-up.** node-4's PD receives a snapshot of the cluster metadata.
8. **Connections.** Existing nodes see node-4 in PD and set up consumers and
   permissions for it. node-4 does the same toward them and starts renewing its
   lease ([service-discovery.md](service-discovery.md#how-nodes-use-pd)).

node-4's local stack (backend, Postgres, NATS, web) works before it joins.
Joining only enables sync with other nodes.

## Seeds and the bootstrap problem

A new node has no member list yet, so it cannot ask PD where the cluster is.
Every decentralized system has this problem: a new node needs at least one
known contact. In saga that contact is a **seed**.

- Seeds are ordinary member addresses, not special servers.
- Any one reachable member is enough; it forwards the join to the leader.
- Fallback order for finding seeds (Planned):
  1. the signed provisioning bundle;
  2. a DNS record (`_pd._tcp`);
  3. static configuration.
- After its first join, a node uses its cached member list, not the seeds.

## Restart

A restarting node rejoins using its persisted Raft state and its cached member
list. It sends no join request.

## Removal

1. The node's intermediate certificate is added to PD's revocation list.
2. All nodes drop its connections and delete its consumers.
3. Its join attempts are refused.
4. Its record is marked `revoked`.

Approval is re-checked on every connection (the handshake checks the
revocation list), not granted permanently.

## Future (Planned)

If auto-approval proves insufficient:

- explicit admin approval, or 2-of-N approval by existing members;
- a CLI to list, remove and promote members.

## Open questions

1. **Removing a voter.** The removal steps above mark the node revoked. It is
   not written down whether a revoked voter is also removed from the Raft
   configuration, and who promotes a replacement.
2. **Who promotes learners.** Promotion of nodes 2 and 3 is described, but not
   whether it is manual or automatic.
3. **Dev stack.** The compose stack starts all three PDs at once. With
   bootstrap off by default, one of them will need `PD_BOOTSTRAP=true` and the
   others a seed list.
