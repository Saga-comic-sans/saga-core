# Scope and issues

- Work is cut into GitHub issues. An issue does **one job**; anything not in its scope is out of scope, even when it looks related.
- Read the issue (`gh issue view <n>`) and the guides of the area before planning. Check its blockers are merged.
- Anything ambiguous, or a rule in the issue that conflicts with a guide: stop and ask the owner.
- A change the issue did not ask for becomes a new issue, not part of the current PR.
- A contract change ships in the same PR as the endpoint that needs it ([contracts](../contracts.md)).

The commands `/implement-ticket` and `/review-pr` run this workflow ([ai-workflow](ai-workflow.md)).
