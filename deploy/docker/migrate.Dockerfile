# syntax=docker/dockerfile:1
# Build context: repo root. Runs `goose up` against the hospital's Postgres, then exits.
FROM golang:1.27-alpine AS build
ARG GOOSE_VERSION=v3.30.2
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" \
    -tags='no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' \
    github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}

# Alpine (not distroless) so the entrypoint can exit 0 when there are no
# migrations yet: `goose up` fails with "no migration files found".
FROM alpine:3.22
COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY db/migrations /migrations
COPY <<'EOF' /usr/local/bin/migrate
#!/bin/sh
set -eu
if ! ls /migrations/*.sql >/dev/null 2>&1; then
  echo "migrate: no migrations in /migrations, nothing to do"
  exit 0
fi
exec goose "${@:-up}"
EOF
RUN chmod 0755 /usr/local/bin/migrate
ENV GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=/migrations
USER nobody
ENTRYPOINT ["/usr/local/bin/migrate"]
CMD ["up"]
