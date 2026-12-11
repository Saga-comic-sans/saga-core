# Principles

## Product

saga is a distributed, local-first hospital management system. Each hospital runs its own stack (Go node, web app,
PostgreSQL, NATS, PD) and exchanges data with the other hospitals over mTLS. Every change is judged against these:

1. **Local first.** A hospital never stops working because of the WAN, another hospital or the metadata service. Offline is a
   state, not an error ([architecture](../backend/architecture.md)).
2. **Single-writer ownership.** Each record has a home hospital; only it writes the record. Others hold read-only replicas
   with a last-synced time. No cross-hospital consensus for patient data.
3. **No lost events, no double effects.** Inter-hospital events go through outbox and inbox.
4. **Auditable and private by default.** Cross-hospital access is traced; patient data never leaves a node for an AI tool,
   except the assistant's language model (Grid AI), approved by the owner: it gets only what its tools return, and it is off
   unless `GRID_API_KEY` is set.
5. **Calm UI.** The design system is `web/DESIGN.md`; red means a patient is at risk.

## Engineering

1. **The smallest change that fully solves the issue.** No speculative abstractions, no "for later" scaffolding.
2. **The stack is fixed:** Go, PostgreSQL, sqlc, goose, NATS, gRPC, protobuf; React 19, Vite, TypeScript strict, TanStack Router
   and Query, Tailwind v4, react-aria-components, zustand, sonner, motion, Phosphor icons. A new dependency needs the owner's yes.
3. **One rule, one place.** Rules live in `guides/`; `AGENTS.md` files only link here.
4. **Generators, not hand-made folders.** New web features come from `make new-feature`.
5. **The contract is the spec.** `backend/api/openapi.yaml` is the source of every request and response shape ([contracts](../contracts.md)).
6. **Never hide a failure.** Report what failed and what was skipped.
