# Product context for the landing page

The full product definition lives in the PRD (`Devfest26/PRD.md`, v0.5). This file only records what the landing page needs and what the PRD does not say. Requirements and user flows for the product itself are in the PRD; no separate `REQUIREMENTS.md` / `USER-FLOWS.md` is written because nothing new would go in them.

## What SAGA is (one line)

A hospital information system that runs on each hospital's own node and lets hospitals exchange requests, resources and records directly with each other, with no central server, and keep working offline.

## Product focus (from the team, 2026-12-11)

The core product is the **communication layer between hospitals**: requests and workflows between peers, shared resources, discovery, mTLS, offline queueing and catch-up. In-hospital management (patients, records, resources, analytics, assistant) is the demo context that shows the layer inside a full system. The landing page should lead with the inter-hospital layer.

## Landing page audience

- DevFest Algiers 2026 jury and visitors (first contact, desktop, projector).
- Hospital staff of a seeded demo node who need to sign in or join a node.

## What the landing page must do

- Say what SAGA is and for whom on the first screen, with one hard fact.
- Primary action: **Sign in** (or **Open SAGA** when a session exists, via `useMe()`). Secondary: **Join a node** (`/join`).
- Show the real product, in the dashboard's own visual language (DESIGN.md v1.1).
- Work at 375, 768 and 1440 widths; light ground; respect reduced motion.

## Known facts usable as copy (from PRD and the seeded demo)

- 8 hospitals in the demo network; this node is CHU Alger, node-03.
- Requests wait in the outbox while offline and are sent automatically when the link returns, without duplicates.
- Each record has one home hospital that orders its changes.
- mTLS between nodes, tamper-evident audit trail, read-only sharing with purpose and expiry (D-24).
- Danger levels set how fast a workflow must be answered; escalation if nobody answers.

## Open questions

- The landing page has hard-coded English; the app supports en / fr / ar (RTL). Translating the landing is not requested; listed as an open item.
