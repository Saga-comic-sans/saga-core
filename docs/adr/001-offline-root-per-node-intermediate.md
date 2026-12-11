# ADR-001: Offline root CA and one intermediate CA per node

- **Status:** accepted (implementation Planned)
- **Date:** 2026-12-11
- **Deciders:** saga maintainers

## Context

Every connection between nodes uses mTLS, so every node needs certificates for
its gRPC, NATS and PD services. If one CA key signed everything and lived on a
node, compromising that node would let an attacker issue certificates for any
node. Service certificates should be short-lived and renewed automatically,
which needs a signing key that is online on each node.

## Decision

- A self-signed **root CA** whose private key is kept offline (air-gapped
  machine or hardware key) and never on a node. The root certificate is the
  trust anchor on every node. The root signs only node intermediates.
- One **intermediate CA per node**. Its key is generated on the node and never
  leaves it. Its certificate carries a name constraint limiting it to that
  node's names (e.g. `*.node-4.saga`).
- The intermediate signs that node's short-lived **service certificates**
  (e.g. 30 days), renewed automatically.

Details: [pki-and-mtls.md](../pki-and-mtls.md).

## Alternatives considered

- **Single online CA for all nodes** — one compromised host can impersonate
  every node.
- **Root signs service certificates directly** — the root key would have to be
  online for every renewal.
- **Intermediates without name constraints** — a compromised node could issue
  certificates for other nodes' names.

## Consequences

- A compromised node can only issue certificates for its own names.
- Revoking a node means revoking one intermediate; other nodes are unaffected.
- Adding a node needs a manual offline signing step.
- Each node runs a local CA (step-ca or similar) and renewal automation.
- The dev script must be changed to produce this hierarchy; it creates one flat
  CA today.

## When to revisit

- If the offline signing step blocks adding nodes at the rate needed.
- If a TLS library used by gRPC, NATS or PD does not enforce name constraints.
