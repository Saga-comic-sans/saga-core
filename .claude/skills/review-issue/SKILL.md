---
name: review-issue
description: Find the open pull request for a saga GitHub issue and review it. Use when asked to review an issue (a number or #n) rather than a PR.
---

# Review an issue

1. `gh issue view <n>`.
2. Find its PR: `gh pr list --state open --search "<n> in:title,body"` (or the PR whose body says `Refs #<n>`).
3. None found: tell the owner. Several: ask which one.
4. Run the `review-pr` skill on it.
