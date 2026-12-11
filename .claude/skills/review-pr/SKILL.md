---
name: review-pr
description: Review a saga pull request against its issue, the guides and the gate, and produce one set of findings. Use only when asked to review a PR.
---

# Review a pull request

## 1. Gather

`gh pr view <n>`, `gh pr diff <n>`, `gh pr checks <n>`; the linked issue (`Refs #<n>`): scope, out of scope, acceptance criteria; the guides of every area the diff touches.

## 2. Check, in this order

1. **Scope**: everything is in scope; nothing from out of scope; no unrelated refactors (`spec-guardian`).
2. **Acceptance criteria**: each is met and has a test that would fail without the change.
3. **System rules** ([domain-rules](../../../guides/general/domain-rules.md)): single-writer ownership, outbox/inbox in the same transaction, never blocking on the hub or PD, audit rows, no real patient data.
4. **Architecture**: layers, barrels, thin routes, generators used, contract changed spec-first with every consumer (`architecture-guardian`, `backend-guardian`).
5. **Security**: authorisation on every handler, no secrets, parameterised SQL, protected files untouched.
6. **UI**: `web/DESIGN.md` tokens, loading/empty/error states, three catalogues, accessibility (`ui-guardian`, `state-architect`).
7. **Gate**: CI green; no disabled rules, skipped tests or edits to protected files.

## 3. Report

Findings as: `file:line`, what is wrong, the rule (guide link), the fix. Severity: **must fix** (blocks merge), **should fix**, **nit**.
Post a review (`gh pr review <n> --comment` or `--request-changes`) only when the owner asks; never `--approve`, never merge.
