# Copilot instructions

Follow [AGENTS.md](../AGENTS.md) (root, then the `AGENTS.md` of the area you touch) and [guides/](../guides/README.md).

Non-negotiables:

1. Stay inside the issue's scope; nothing from out of scope.
2. The HTTP contract is `backend/api/openapi.yaml`: change it first, regenerate, then every consumer.
3. New web features come from `make new-feature`; no new files in the legacy flat web folders.
4. The stack is fixed: nothing new in `web/package.json` or `backend/go.mod` without the owner.
5. Hospitals stay local-first: single-writer ownership, outbox and inbox events, never block on the hub or PD.
6. Never read or write `.env` files; no real patient data.
7. Never edit protected or generated files; never disable a rule or check to get green.
8. `make check` passes before done; report honestly.
9. Conventional Commits, PR to `master` with `Refs #<n>`, no Co-Authored-By or "generated with" lines.
10. UI follows `web/DESIGN.md`.
