# ADR-002: Auto-approval of nodes based on the certificate chain

- **Status:** accepted (implementation Planned)
- **Date:** 2026-12-11
- **Deciders:** saga maintainers

## Context

A new node must be admitted to PD before other nodes sync with it. Admission
needs a decision by someone trusted. An admin already makes that decision
when signing the node's intermediate CSR with the offline root key. A second
approval step inside PD would repeat it.

## Decision

Signing the node's intermediate certificate with the root is the approval to
join. When a node calls `Join`, the PD leader verifies the certificate chain
itself (it does not trust the seed that forwarded the request):

- valid chain to the root;
- not expired;
- not revoked (PD revocation list);
- certificate name matches the claimed node ID.

If all checks pass, the leader adds the node as a learner and records it as
`approved`. Otherwise the join is rejected. The join request is only the
delivery mechanism.

Details: [node-lifecycle.md](../node-lifecycle.md).

## Alternatives considered

- **Explicit admin approval in PD** — a second manual step for the same
  decision.
- **2-of-N approval by existing members** — stronger, but needs tooling and
  members to be available.

## Consequences

- Joining needs no action inside the cluster beyond the offline signing.
- Anyone holding a validly signed intermediate can join, so root key custody is
  the whole access control.
- Removal relies on the revocation list; approval is re-checked on every
  connection.

## When to revisit

- If the root key cannot be kept offline and controlled.
- If governance requires more than one person to admit a node: move to
  explicit or 2-of-N approval with a members CLI.
