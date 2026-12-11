# PKI and mTLS

This document describes how saga nodes get identities and how they prove them
on every connection. Discovery is in [service-discovery.md](service-discovery.md),
joining and removal in [node-lifecycle.md](node-lifecycle.md), and the network
layers in [networking.md](networking.md).

> **Status.** The dev hierarchy (offline root, one intermediate per node,
> 30-day service certificates) and the `mtls` package exist; see
> [Development](#development). No service uses them yet, and revocation
> through PD and automatic renewal are **Planned**.

## Definitions

- **Key pair.** A private key and a public key. The private key signs; the
  public key verifies those signatures. Every key pair is generated
  independently from random data. Keys are never derived from other keys.
- **Certificate.** A subject name, the subject's public key, the issuer's name,
  a validity period and extensions, all signed with the issuer's private key.
- **CSR (certificate signing request).** A public key and a requested name,
  signed with the requester's own private key to prove the requester holds that
  key. A CSR is not a certificate; nothing trusts it until a CA signs a
  certificate from it.
- **CA (certificate authority).** A key pair and a certificate that is allowed
  to sign other certificates.
- **PKI vs mTLS.** PKI creates and manages identities: CAs, issuance,
  revocation. mTLS (mutual TLS) is the connection protocol that uses those
  certificates on every connection, with both sides presenting one.

## Hierarchy

```mermaid
flowchart TD
    ROOT["Root CA<br/>self-signed<br/>private key offline"]
    I1["node-1 intermediate CA<br/>name constraint: node-1.saga"]
    I2["node-2 intermediate CA<br/>name constraint: node-2.saga"]
    S1G["node-1 gRPC cert"]
    S1N["node-1 NATS cert"]
    S1P["node-1 PD cert"]
    S2G["node-2 gRPC cert"]
    S2N["node-2 NATS cert"]
    S2P["node-2 PD cert"]

    ROOT -->|signs| I1
    ROOT -->|signs| I2
    I1 -->|signs| S1G
    I1 -->|signs| S1N
    I1 -->|signs| S1P
    I2 -->|signs| S2G
    I2 -->|signs| S2N
    I2 -->|signs| S2P
```

**Root CA.** Self-signed. Its private key is kept offline, on an air-gapped
machine or a hardware key, and is never present on any node. The root
certificate is installed on every node as the trust anchor. The root signs
only node intermediates.

**Node intermediate CA (one per node).** The key pair is generated on the node
and the private key never leaves it. Its certificate is signed by the root and
carries a name constraint that limits it to that node's names (for node-4,
names under `node-4.saga`, e.g. `*.node-4.saga`). A compromised intermediate
can therefore only issue certificates for its own node. It runs on the node
(step-ca or similar, Planned) and signs that node's service certificates.

**Service certificates (per service, per node).** One each for gRPC, NATS and
PD. Each service generates its own key pair, and the node's intermediate signs
it. They are short-lived (e.g. 30 days) and renewed automatically by the
intermediate. The SANs (subject alternative names) contain the address peers
actually dial: a DNS name or an IP, and container names in development.

## Issuing flow

```mermaid
sequenceDiagram
    participant RT as Offline machine (root key)
    participant N as node-4
    participant SVC as node-4 services (gRPC, NATS, PD)

    Note over RT: Once: create root key pair<br/>and self-signed root cert
    N->>N: Generate intermediate key pair
    N->>N: Create intermediate CSR
    N->>RT: Carry CSR (public material only)
    RT->>RT: Sign with root private key,<br/>add name constraint node-4.saga
    RT->>N: Intermediate certificate + root certificate
    N->>N: Install intermediate cert and root cert
    SVC->>SVC: Each service generates its key pair + CSR
    SVC->>N: CSR
    N->>SVC: Service certificate (signed by intermediate)
```

1. The root key pair and self-signed root certificate are created once, on the
   offline machine.
2. node-4 generates its intermediate key pair and a CSR.
3. The CSR is carried to the offline machine.
4. The CSR is signed with the root private key, adding the name constraint.
5. The intermediate certificate (and the root certificate) are installed on
   node-4.
6. Each of node-4's services generates its own key pair and CSR.
7. node-4's intermediate signs each service CSR and returns the certificate.

Only public material (CSRs and certificates) ever moves between machines.
Private keys stay where they were generated.

## mTLS handshake between node-1 and node-2

```mermaid
sequenceDiagram
    participant A as node-1 (client)
    participant B as node-2 (server)

    B->>A: Service cert + node-2 intermediate cert
    A->>A: Verify chain to root, expiry, name,<br/>name constraints, PD revocation list
    A->>B: Service cert + node-1 intermediate cert
    B->>B: Verify intermediate signature with root public key
    B->>B: Verify service cert signature with intermediate public key
    B->>B: Check expiry, name match, name constraints,<br/>PD revocation list
    B->>A: Challenge (handshake data)
    A->>B: Signature over challenge with node-1 service private key
    B->>B: Verify signature with public key from node-1 service cert
    A->>B: Same proof in reverse (node-2 signs, node-1 verifies)
    Note over A,B: Both sides verified: channel encrypted
```

Steps, from node-2's point of view:

1. node-1 sends its service certificate and its intermediate certificate (the
   chain).
2. node-2 verifies the intermediate's signature with the root public key from
   its own root certificate.
3. node-2 verifies the service certificate's signature with the intermediate's
   public key.
4. node-2 checks expiry, that the name matches the expected peer, that the
   name is within the intermediate's name constraints, and that the
   intermediate is not on PD's revocation list.
5. node-2 sends a challenge. node-1 signs it with its service private key, and
   node-2 verifies the signature with the public key in node-1's service
   certificate. In TLS 1.3 the challenge is the handshake transcript, which
   includes fresh random values from both sides.
6. The same happens in reverse, so node-1 verifies node-2. The channel is then
   encrypted.

**Why step 5 matters.** Certificates are public: anyone who has connected to
node-1 has a copy of its certificate and can send it. Steps 1–4 only show that
the certificate is valid. Step 5 shows that the sender holds the matching
private key, and only that proves the sender is node-1.

## What lives where

| Location | Holds |
|---|---|
| Offline machine | Root private key (and root certificate) |
| Every node | Root certificate (trust anchor) |
| Every node | Its own intermediate private key and intermediate certificate |
| Every node | Each service's private key and service certificate (gRPC, NATS, PD) |

No node holds the root private key or another node's private keys.

## Revocation

Revoking a node means adding its intermediate certificate to the revocation
list stored in PD. Every node checks that list during the handshake (step 4),
so every node rejects chains through the revoked intermediate on the next
handshake. The root and other nodes' intermediates are unaffected; no other
certificate needs to be reissued. Node removal is described in
[node-lifecycle.md](node-lifecycle.md#removal).

## Development

`deploy/pki/pki.sh` builds the hierarchy locally, one node at a time, in
`deploy/pki/out/` (gitignored). Dev keys must never be used outside local
development.

| Command | Make target | Does |
|---|---|---|
| `pki.sh init-root` | `make certs` (when missing) | Root key in `out/offline/root.key`, `out/root.crt` (10 years, `pathlen:1`) |
| `pki.sh new-node <node>` | `make certs`, `make certs-node NODE=<node>` | Intermediate for `<node>` (5 years, `pathlen:0`, permitted `DNS:<node>.saga`), and the age backup key pair when `age` is installed |
| `pki.sh issue <node>` | `make certs`, `make certs-node` | `grpc`, `nats`, `pd`, `backup` certs (30 days) with `DNS:<svc>.<node>.saga` and `URI:spiffe://saga/<node>/<svc>`, chain files, `openssl verify` of each |
| `pki.sh renew <node>` | `make certs-renew` | New service certs, same intermediate |
| `pki.sh list` | `make certs-list` | Expiry of the root, each intermediate and each service cert |

`out/offline/` stands in for the offline machine and is never mounted into a
container. Admitting a node signs only that node's intermediate; existing
nodes are untouched.

### Identities per node

| Service | DNS SAN | SPIFFE ID | Used for |
|---|---|---|---|
| `grpc` | `grpc.<node>.saga` | `spiffe://saga/<node>/grpc` | Requests between node backends |
| `nats` | `nats.<node>.saga` | `spiffe://saga/<node>/nats` | The node's NATS server |
| `pd` | `pd.<node>.saga` | `spiffe://saga/<node>/pd` | PD (Raft metadata) |
| `backup` | `backup.<node>.saga` | `spiffe://saga/<node>/backup` | WAL/backup agent (gRPC streams) |

Each service presents `<svc>.chain.crt` (its certificate followed by the
node's intermediate), because peers hold only `root.crt`.

Backups use three separate keys (Planned, only the keys exist):

- **In transit:** mTLS between `backup` agents, with the `backup` service key.
- **Secrecy at rest:** segments encrypted with the node's age public key
  (`out/<node>/backup.pub`); only the offline age key
  (`out/offline/backup-<node>.key`) decrypts them.
- **Origin and integrity at rest:** the agent signs each segment's SHA-256
  with its `backup` service key; the signature and chain are stored with the
  segment and verified on restore.

### The mtls package

`backend/internal/platform/mtls` turns those files into TLS configs. No service
uses it yet.

| Function | Does |
|---|---|
| `ServerConfig(chain, key, root, opts...)` | TLS 1.3 server; requires a client certificate that chains to the root |
| `ClientConfig(chain, key, root, serverName, opts...)` | TLS 1.3 client; trusts only the root; the server must present `serverName` |
| `WithRevocation(checker)` | Revocation check on every handshake (default `AllowAll` until PD's list exists) |
| `WithPeerCheck(RequireService("grpc"))` | Accept only peers of the listed services |
| `PeerNodeID(cert)` | Returns `<node>, <service>` from the SPIFFE ID |

On every connection, both sides run these checks in order. Any failure closes
the connection.

1. The chain is valid: service cert → node intermediate → root, none expired.
2. The intermediate stayed within its name constraint (`*.<node>.saga`).
3. The server's certificate carries the name the client dialled.
4. The peer proves it holds the private key (TLS handshake signature).
5. The revocation check passes. It runs in `VerifyConnection`, so resumed
   sessions are checked too.
6. The peer checks pass, e.g. `RequireService`.

`PeerNodeID` also requires the DNS SAN `<svc>.<node>.saga` to match the
SPIFFE ID. Name constraints cover DNS names only, so without this check node-a's
intermediate could issue a SPIFFE ID claiming node-b.

Renewed key pairs are picked up without a restart: the files' modification
times are checked on each handshake. A broken or half-written file keeps the
last good pair in use.

### Testing locally

```sh
make certs                                    # root + node-a, node-b, node-c
make certs-list                               # expiries
cd backend && go test -race ./internal/platform/mtls/
```

The Go tests build their own throwaway PKI. They cover:

- a valid handshake;
- a certificate from another root, and a client trusting another root;
- a missing intermediate and a wrong server name;
- name-constraint violations on the server and the client side;
- a revoked peer, and a service that is allowed or not allowed;
- TLS 1.2 refused;
- hot reload;
- `PeerNodeID` parsing.

Chain checks with OpenSSL, from the repository root:

```sh
P=deploy/pki/out
openssl verify -CAfile $P/root.crt -untrusted $P/node-a/ca.crt $P/node-a/grpc.crt   # OK
openssl verify -CAfile $P/root.crt $P/node-a/grpc.crt                               # fails: no intermediate
openssl verify -CAfile $P/root.crt -untrusted $P/node-a/ca.crt $P/node-b/grpc.crt   # fails: wrong node
```

A real mTLS handshake between node-a (server) and node-b (client), in two
terminals:

```sh
openssl s_server -accept 9443 -tls1_3 -Verify 2 -verify_return_error \
  -cert $P/node-a/grpc.crt -key $P/node-a/grpc.key -cert_chain $P/node-a/grpc.chain.crt \
  -CAfile $P/root.crt

openssl s_client -connect 127.0.0.1:9443 -tls1_3 -verify_return_error \
  -servername grpc.node-a.saga -verify_hostname grpc.node-a.saga \
  -cert $P/node-b/grpc.crt -key $P/node-b/grpc.key -cert_chain $P/node-b/grpc.chain.crt \
  -CAfile $P/root.crt </dev/null
```

Expect `Verify return code: 0 (ok)`. It fails with `-verify_hostname
grpc.node-c.saga` (wrong name) or without the client's `-cert_chain` (missing
intermediate).

A simulation of several nodes calling each other with the `mtls` package
(dev only), run from `backend/` after `make certs`:

```sh
go run ./cmd/mtlssim                       # node-a, node-b, node-c
go run ./cmd/mtlssim node-a node-b node-c node-d
```

It runs four steps:

1. Every node calls every other node and must succeed. Each server reports the
   caller's identity, which it read from the caller's certificate.
2. A `backup` identity calls a gRPC server and is rejected:
   `peer service not allowed`.
3. A client expects the wrong server name and rejects the server:
   `certificate is valid for grpc.node-b.saga, not grpc.node-c.saga`.
4. The simulator waits while you run `make certs-renew` in another terminal,
   then calls again. The running server presents its renewed certificate (a
   new serial) without a restart.

Adding a node changes nothing for the others: `make certs-node NODE=node-d`
leaves the fingerprint of `out/node-a/ca.crt` unchanged, and node-d is trusted
by every node through the root alone.

### Legacy certificates

The running compose stack still uses the old flat dev CA
(`deploy/pki/gen-dev-certs.sh`, `make certs-legacy`, run by `make up`) for its
hub-and-leaf NATS links until the services are wired to the new certificates.

## Open questions

1. **Legacy certificates still in use.** The compose stack mounts the flat
   dev CA's `nats-hub` and `nats-<h>` certificates (825 days, SANs
   `<name>`, `saga-<name>`, `localhost`, `127.0.0.1`). They go away when NATS,
   gRPC, PD and the backup agent are wired to `pki.sh` certificates.
2. **Automatic renewal.** `pki.sh renew` reissues service certificates on
   demand; nothing renews them before the 30 days run out yet.
3. **Where the revocation check runs.** Standard TLS libraries check CRLs or
   OCSP, not a list stored in PD. Each service (gRPC, NATS, PD) needs a way to
   apply PD's list during the handshake; for NATS this is not solved yet.
