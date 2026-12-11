# ADR-003: Seeds delivered in a signed provisioning bundle

- **Status:** accepted (implementation Planned)
- **Date:** 2026-12-11
- **Deciders:** saga maintainers

## Context

A new node has no member list and must contact at least one existing member
to join. Hard-coded seed addresses go stale as nodes are added and removed.
The admin already gives the node its signed intermediate certificate, so the
same step can deliver current contacts.

## Decision

The admin generates a signed provisioning bundle containing the root
certificate, the node's intermediate certificate and a seed list exported from
the live cluster's current PD members. Seeds are ordinary member addresses;
any reachable one is enough.

Fallback order for finding seeds: signed bundle → DNS record (`_pd._tcp`) →
static configuration. After the first join, the node uses its cached member
list, not the seeds.

Details: [node-lifecycle.md](../node-lifecycle.md#seeds-and-the-bootstrap-problem).

## Alternatives considered

- **Static seed list in configuration only** — goes stale.
- **DNS only** — needs a DNS zone maintained for the cluster.
- **Dedicated seed servers** — adds special infrastructure that can fail.

## Consequences

- Seeds reflect the cluster at the time the node is provisioned.
- A bundle format, signing and verification have to be designed and built.
- If all seeds in the bundle are unreachable, the node falls back to DNS or
  static configuration.

## When to revisit

- If the time between provisioning and first start is long enough that bundle
  seeds are routinely stale.
- If nodes are provisioned automatically without an admin step.
