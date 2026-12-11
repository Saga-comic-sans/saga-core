---
description: Review a pull request against its issue, the guides and the gate (skill review-pr)
---

Load skill `review-pr` and run it on pull request `$ARGUMENTS`: `gh pr view`, `gh pr diff`, `gh pr checks`, the linked issue, then the guardians `spec-guardian`, `architecture-guardian`, `backend-guardian`, `ui-guardian`, `state-architect` on the diff.
Report findings as `file:line`, what is wrong, the rule, the fix, with severity must fix, should fix or nit. Post a review only when the owner asks; never approve and never merge.
