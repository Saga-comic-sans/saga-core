# Networking

This document describes the layers a saga node goes through to talk to other
nodes, and how nodes reach each other. Identities are in
[pki-and-mtls.md](pki-and-mtls.md), discovery in
[service-discovery.md](service-discovery.md), and joining in
[node-lifecycle.md](node-lifecycle.md).

> **Status: Planned.** Firewall allowlists, automatic nftables updates and
> WireGuard are not built. Today nodes run in Docker Compose and reach each
> other over Docker networks.

## Layers

```mermaid
flowchart TB
    L1["1. Identity (PKI)<br/>root, node intermediate, service certs"]
    L2["2. Network reachability<br/>direct IP/DNS + firewall allowlists, or WireGuard"]
    L3["3. Secure channel (mTLS)<br/>verify chain, prove private key, encrypt"]
    L4["4. Discovery (PD)<br/>member list, addresses, liveness, revocation"]
    L5["5. Data<br/>NATS events + gRPC calls"]
    L1 --> L2 --> L3 --> L4 --> L5
```

**1. Identity (PKI).** Each node has an intermediate CA signed by the offline
root, and each service has a certificate signed by that intermediate. Without
an identity a node cannot complete any handshake.
See [pki-and-mtls.md](pki-and-mtls.md).

**2. Network reachability.** Packets from one node must arrive at another
node's gRPC, NATS and PD ports. This is either direct (public IP or DNS, or an
existing private network, with firewall allowlists) or through WireGuard.

**3. Secure channel (mTLS).** Every connection between nodes uses mutual TLS:
both sides present a certificate chain, verify the other's chain, prove they
hold their private key, and then encrypt the channel.

**4. Discovery (PD).** PD tells a node which members exist, their addresses,
whether they are alive and whether they are revoked. PD traffic itself runs
over mTLS. See [service-discovery.md](service-discovery.md).

**5. Data.** Events flow over NATS (durable consumers on each peer's `OUT_`
stream) and on-demand reads over gRPC. See
[nats-architecture.md](nats-architecture.md).

### Setup order for a node

```mermaid
sequenceDiagram
    participant N as node-4
    participant P as Peers
    N->>N: 1. Get identity: intermediate signed by root,<br/>service certs signed by intermediate
    N->>P: 2. Make ports reachable (allowlists or WireGuard)
    N->>P: 3. Open mTLS connection to a seed's PD
    N->>P: 4. Join PD, receive member list
    N->>P: 5. Create NATS consumers, start gRPC calls
```

Each layer depends on the one below it. A node with an identity but no
reachability cannot join; a node that is reachable but has no valid identity
is rejected at layer 3.

## Default: no tunnel

Nodes reach each other directly, over public IPs or DNS names, or over a
private network that already exists between sites.

- The gRPC, NATS and PD ports are open **only to the other nodes' IPs**,
  through firewall allowlists.
- mTLS provides encryption and service identity.

```mermaid
flowchart LR
    subgraph N1["node-1"]
        FW1["firewall<br/>allow node-2, node-4"]
        S1["gRPC / NATS / PD"]
    end
    subgraph N2["node-2"]
        FW2["firewall<br/>allow node-1, node-4"]
        S2["gRPC / NATS / PD"]
    end
    S1 <-->|mTLS over public IP/DNS| FW2
    S2 <-->|mTLS over public IP/DNS| FW1
    X["other hosts"] -. dropped .-> FW1
```

Costs:

- The service ports are visible to scans, as filtered ports.
- The firewall allowlists must be updated on each join. Planned: each node
  updates its own nftables rules from PD's member list.
- Nodes behind NAT cannot be reached.

## Optional: WireGuard

Use WireGuard when nodes are behind NAT or must not expose their service ports.

- WireGuard uses its own machine keys, separate from the PKI.
- It exposes one UDP port, which does not respond to unauthenticated packets.
- Each node gets a private IP on the WireGuard network, and the gRPC, NATS and
  PD ports are reached only through it.
- mTLS still runs inside the tunnel. WireGuard authenticates machines; mTLS
  authenticates services.

```mermaid
flowchart LR
    subgraph N1["node-1"]
        WG1["wg0<br/>private IP"]
        S1["gRPC / NATS / PD"]
    end
    subgraph N2["node-2"]
        WG2["wg0<br/>private IP"]
        S2["gRPC / NATS / PD"]
    end
    WG1 <-->|"WireGuard UDP<br/>(machine keys)"| WG2
    S1 -.->|mTLS inside tunnel| S2
```

**Headscale** is an alternative when no node can open any port. Its
coordination server is central, but data flows directly between nodes.

Switching from direct connections to WireGuard later only changes the
addresses registered in PD. Certificates, consumers and application code are
unaffected, as long as the certificate SANs cover the new addresses.

## Local development

In Docker Compose, Docker networks provide reachability. Container names are
used as addresses in certificates (SANs) and, once it exists, in PD. There is
no firewall allowlist and no WireGuard.

## Open questions

1. **WireGuard: recommended or optional.**
   [nats-architecture.md](nats-architecture.md) recommends a WireGuard mesh
   between nodes. This document makes WireGuard optional and direct
   connections with firewall allowlists the default
   ([ADR-004](adr/004-wireguard-optional.md)).
2. **Dev topology.** The compose stack still runs a shared NATS hub with leaf
   nodes (`saga-wan` network), not direct node-to-node NATS connections.
3. **SANs after switching addresses.** Moving a node to a WireGuard IP needs
   service certificates whose SANs contain that IP or a DNS name that resolves
   to it. Whether certificates are reissued or names are used everywhere is
   not decided.
