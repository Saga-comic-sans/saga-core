# VPS deployment

Four saga hospitals on one VPS, each in its own Incus system container on its own bridge, reachable only through a
self-hosted ngrok 1.x relay. Browsers get HTTPS with a Let's Encrypt certificate for `<ip>.sslip.io` names, so no
domain is needed.

```
browser ── https ──▶ relay (ngrokd :443) ◀── tunnels ── hosp-a | hosp-b | hosp-c | hosp-d
hospitals ─ PD / NATS / backup ─▶ relay :1700N / :1400N / :1900N ─▶ the peer's tunnel (mTLS end to end)
```

| Piece | Where |
| --- | --- |
| `hospital.yml` | one hospital: postgres, migrate, nats, pd, node, backup, web, uplink (ngrok client) |
| `vps.sh` | everything on the VPS host: bootstrap, deploy, admission steps, status |
| `admit.sh` | the laptop side of admitting a hospital (the root key stays on the laptop) |
| `relay/` | ngrokd and client built from pinned source; the systemd unit for the relay |
| `github/deploy-vps.yml` | the CD workflow; copy it to `.github/workflows/` (CI files are owner-protected) |

Ports per hospital `N` (a=1 … d=4): PD `1700N`, NATS `1400N`, backup `1900N`, local door `300N`.

## 1. Fresh VPS (once)

Ubuntu 24.04 or later, KVM, 4 CPU / 8 GB. As root: create a sudo user with your SSH key, disable password login
(check `/etc/ssh/sshd_config.d/*cloud-init*.conf` too), then as that user:

```bash
git clone https://github.com/Saga-comic-sans/saga-core.git && cd saga-core   # or rsync your checkout
sudo apt-get install -y incus && sudo adduser "$USER" incus-admin && newgrp incus-admin
deploy/vps/vps.sh bootstrap
```

`bootstrap` is idempotent: swap, firewall, Incus storage, five bridges, the hospital profile (2 CPU, 1.5 GB, 20 GB),
isolation between bridges, the relay with its public ports, hosp-a/b/c with Docker and their local doors, `*.saga`
DNS, and the Let's Encrypt certificate.

## 2. CD (once)

1. Copy the workflow: `cp deploy/vps/github/deploy-vps.yml .github/workflows/` and merge it.
2. On the VPS, a deploy key: `ssh-keygen -t ed25519 -f ~/.ssh/gh-deploy -N '' && cat ~/.ssh/gh-deploy.pub >> ~/.ssh/authorized_keys`
3. Repository secrets: `VPS_HOST` (the IP), `VPS_USER`, `VPS_SSH_KEY` (contents of `~/.ssh/gh-deploy`),
   `VPS_KNOWN_HOSTS` (output of `ssh-keyscan <ip>` from your laptop).

**Actions → Deploy to VPS → Run workflow** builds the six images on GitHub, pushes them to GHCR and rolls them out one
hospital at a time; each must be healthy before the next starts. Tick *relay* to also restart ngrokd with the new image.
The first run also installs ngrokd in the relay.

## 3. Admit each hospital (once per hospital, from the laptop)

```bash
VPS_IP=189.105.62.56 deploy/vps/admit.sh a "CHU Mustapha" Algiers 36.7538 3.0588
VPS_IP=189.105.62.56 deploy/vps/admit.sh b "CHU Oran" Oran 35.6971 -0.6308
VPS_IP=189.105.62.56 deploy/vps/admit.sh c "CHU Constantine" Constantine 36.3650 6.6147
```

The hospital makes its own key; only the CSR and the signed bundle travel. Confirm a signature only when the
fingerprint matches the one the VPS printed. hosp-a bootstraps PD; the others join through `pd.node-a.saga:17001`.
Load the demo data with `incus exec hosp-<h> -- docker exec node /node seed`.

## 4. Adding hosp-d live

```bash
deploy/vps/vps.sh add-hospital d                                              # on the VPS
VPS_IP=189.105.62.56 deploy/vps/admit.sh d "CHU Tlemcen" Tlemcen 34.8828 -1.3167   # on the laptop
```

## Operations

| Task | Command |
| --- | --- |
| health of everything | `vps.sh status` |
| one hospital's logs | `incus exec hosp-b -- docker logs -f node` |
| restore point / roll back | `incus snapshot create hosp-b demo` / `incus snapshot restore hosp-b demo`; delete it after the demo (`incus snapshot delete hosp-b demo`) |
| renew HTTPS (90 days) | `vps.sh relay-tls && vps.sh relay-up` |
| PD admin API | `vps.sh admin-door`, then `ssh -N -L 7441:127.0.0.1:7441 <user>@<ip>` from the laptop |
| chaos | `CHAOS_TARGET=incus CHAOS_HOSPITALS="a b c" deploy/chaos/chaos.sh list` |
| narrated demo (7 acts) | `deploy/chaos/demo.sh` (Enter between steps) or `deploy/chaos/demo.sh --auto 8` |
| remove hosp-d to rehearse act 7 again | `vps.sh admin-door`, then from the laptop `POST https://pd.node-a.saga:7441/members/node-d/decommission` with the admin certificate (as for promote), then `incus delete --force hosp-d` on the VPS |
| without a registry | `vps.sh build`, `vps.sh ship b`, `vps.sh ship c`, `vps.sh relay-up` |

## Promoting voters

PD keeps an odd number of voters (1, 3 or 5), so learners are promoted in pairs, in one call:
`POST https://pd.node-a.saga:7441/members/node-b/promote?with=node-c` (admin certificate, through `vps.sh admin-door` and `ssh -L`).

## Disk

All hospitals share the VPS disk, and `incus admin init --minimal` makes a `dir` storage pool: the 20 GB per hospital
is not enforced and every snapshot is a full copy of the container (Docker images, database, backups). Keep at most one
snapshot per container and delete it after the demo; `vps.sh status` prints the disk use. When the disk fills,
Postgres stops in recovery mode, PD loses quorum and Docker commands hang: free space first (`incus snapshot delete`),
then `vps.sh up <h>`.

Postgres archives WAL to the backup agent when a 16 MB segment fills and at least once a day (`archive_timeout=86400`
in `hospital.yml`), next to the daily base backup; an idle hospital can lose up to a day of writes if its disk dies.
Container logs are capped at 30 MB per service and each deploy removes the previous tag's images.

## Known gaps

- ngrokd has no client authentication: anyone who reaches port 4443 can open a tunnel on a free port or subdomain.
  saga's own traffic is unaffected (mTLS with the saga PKI), but restrict 4443 at the provider firewall for anything
  beyond a demo.
- The relay is a single point of failure for inter-hospital traffic; each hospital keeps working locally while it is down.
