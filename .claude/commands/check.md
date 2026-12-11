---
description: Run the full quality gate and the guardian reviews
---

Run, in order, and report each result honestly:

1. `make check`.
2. Delegate the current diff to the relevant guardians: `architecture-guardian`, `backend-guardian`, `ui-guardian`, `state-architect`, `spec-guardian`.

Fix what is wrong, or list what you could not fix. Never claim success if a step failed or was skipped.
