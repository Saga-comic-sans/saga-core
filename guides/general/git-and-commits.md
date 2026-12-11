# Git and commits

- Default branch: `master`. Nobody pushes to it directly; the hooks deny it.
- Work branch: `feat/<issue>-<slug>`, `fix/<issue>-<slug>` for a bug, `chore/<slug>` for repo maintenance.
- One issue = one branch = one PR to `master`, body starting with `Refs #<n>` (template: `.github/pull_request_template.md`).
- Commits follow Conventional Commits: `<type>(<scope>): <description>`; types `build chore ci docs feat fix hotfix perf refactor revert style test`;
  scope is the area (`web`, `backend`, `deploy`, `docs`, a module name). Subject at most 100 characters.
- No `Co-Authored-By`, "Generated with" or other attribution lines (rejected by `.githooks/commit-msg`).
- Never `--no-verify`, never force-push a shared branch, never rewrite published history.
- AI sessions never commit, push, open or merge PRs unless the owner asks in that session.
- Run `make hooks` once per clone to enable the git hooks.
