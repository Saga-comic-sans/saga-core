# Errors

- Return errors, do not panic. Wrap with context: `fmt.Errorf("load patient %s: %w", id, err)`.
- `domain` defines sentinel or typed errors (`ErrNotFound`, `ErrConflict`, `ErrForbidden`, `ErrValidation`); `store` maps driver errors
  (`pgx.ErrNoRows`, unique violations) onto them.
- One function in `internal/node/api` maps domain errors to HTTP status and the error envelope ([http-api](http-api.md)); handlers do not pick statuses.
- A 5xx never leaks internals; log the cause with the request id through `internal/platform/log`.
- Check with `errors.Is` / `errors.As`; never compare messages.
- Goroutines report errors through a channel or `errgroup`; a swallowed error is a bug.

Related: [architecture](architecture.md). Community depth: skill `golang-error-handling`.
