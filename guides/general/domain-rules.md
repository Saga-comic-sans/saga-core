# Domain rules

saga's product and system rules are not duplicated here. Read them where they live, then ask the owner when two sources disagree.

| Question | Source |
| --- | --- |
| What the product must do, user stories, requirement ids (ADM, NET, SHF, OFF, ADT, EMR, WRD, SUR, MAT, LAB, PHA, RAD, PUB, CUS, SEC, PAT, REC, RES, WFL, SRCH, ANA, SET, AST) | `PRD.md` in the parent `Devfest26` repo |
| Product decisions (D-01 …) and non-goals | PRD section 17 and the decision log in the Devfest26 repo (docs/Decisions) |
| System design, core rules, components | [architecture](../../docs/architecture.md) |
| Event exchange between hospitals | [nats-architecture](../../docs/nats-architecture.md) |
| Certificates and mTLS | [pki-and-mtls](../../docs/pki-and-mtls.md) |
| Discovery and PD | [service-discovery](../../docs/service-discovery.md) |
| Joining, restarting and removing a node | [node-lifecycle](../../docs/node-lifecycle.md) |
| Decisions already taken | [docs/adr](../../docs/adr/000-template.md) |
| UI shape, status colours, components | `web/DESIGN.md` |

## Core rules (from `docs/architecture.md`)

- No cross-hospital consensus for patient data; single-writer ownership by `home_hospital_id`.
- UUIDv7 ids. Self-describing events (`event_id`, `origin`, `aggregate`, `aggregate_id`, `version`, `hlc`, `type`,
  `schema_version`, `data`).
- Outbox and inbox for every inter-hospital event. The app never blocks on the hub or on PD.
- Parts marked **Planned** in the docs are not built; do not describe or code them as if they were.

A rule that is missing or contradicts the code: stop and ask the owner, and propose the doc fix.
