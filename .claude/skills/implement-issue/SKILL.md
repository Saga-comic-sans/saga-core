---
name: implement-issue
description: Implement a saga GitHub issue end to end: read it, check blockers, plan, branch, build with the generators and the spec-first flow, test, run the gate, report. Use when asked to implement, build or work on an issue or ticket (a number or #n).
---

# Implement an issue

## 1. Read before planning

1. `gh issue view <n>`: note scope, out of scope, acceptance criteria and blockers. Every blocker must be merged on `master`; otherwise stop and tell the owner.
2. Load `engineering-guides` and read the guides of the area (backend, web, or both) and [domain-rules](../../../guides/general/domain-rules.md) for any product rule.
3. Anything ambiguous, or an issue rule that conflicts with a guide: ask the owner before writing code.

## 2. Plan

Write a short plan in the conversation: files to create or change, endpoints, tests mapped to each acceptance criterion. Nothing outside the issue's scope.

## 3. Branch

`git switch master && git pull && git switch -c feat/<n>-<slug>` (kebab-case slug, at most 40 characters).

## 4. Build

- Endpoint or shape change: spec first (skill `contracts`), then `make gen-openapi` and `make gen-openapi-ts`.
- Go: skills `go-service`, `sqlc-goose`, `nats-outbox`; new migration only with `make migrate-new NAME=<name>`; `make gen` after SQL or proto changes.
- Web: `make new-feature NAME=<name>`; routes stay thin (skill `react-code`); data through the five `api/` files (skill `tanstack-query`).
- Copy goes into the three catalogues (`en`, `fr`, `ar`).

## 5. Test

Each acceptance criterion gets at least one test; write the failing test first. Go: table tests, `domain` through fakes. Web: until a runner exists, the typecheck, the build and the checker are the evidence; say so in the report.

## 6. Gate

`make check`, then `/check` to run the guardians on the diff. Fix everything; never disable a rule, skip a test or edit a protected file to get green.

## 7. Report

What was built per acceptance criterion and the evidence; what was **not** done and why; anything noticed outside scope, proposed as a new issue.
Commit, push and PR **only when the owner asks** ([git-and-commits](../../../guides/general/git-and-commits.md)).
