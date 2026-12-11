# ADR-004: WireGuard optional; direct connections with firewall allowlists by default

- **Status:** accepted (implementation Planned)
- **Date:** 2026-12-11
- **Deciders:** saga maintainers

## Context

Nodes need to reach each other's gRPC, NATS and PD ports. mTLS already
provides encryption and service identity on every connection. A tunnel adds
machine-level authentication and hides ports, but it is another system to run
and key. Some nodes may be behind NAT.

## Decision

- **Default:** direct connections over public IP/DNS or an existing private
  network. gRPC, NATS and PD ports are open only to other nodes' IPs through
  firewall allowlists. Planned: nodes update their own nftables rules from
  PD's member list.
- **Optional:** WireGuard when nodes are behind NAT or must not expose service
  ports. mTLS still runs inside it. Headscale when no node can open any port.

Switching later only changes the addresses registered in PD.

Details: [networking.md](../networking.md).

## Alternatives considered

- **WireGuard required** — extra keys and operations for sites that do not
  need it.
- **No firewall, mTLS only** — ports open to everyone.

## Consequences

- Fewer components by default.
- Service ports are visible to scans (filtered).
- Allowlists must follow membership changes.
- Nodes behind NAT need the WireGuard option.
- [nats-architecture.md](../nats-architecture.md) recommends a WireGuard mesh;
  that is now an open question to reconcile.

## When to revisit

- If most nodes end up behind NAT.
- If policy forbids exposing service ports.
