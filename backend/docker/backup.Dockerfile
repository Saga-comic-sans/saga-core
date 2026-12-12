# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/saga-backup ./cmd/backup && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/saga-restore ./cmd/saga-restore

FROM postgres:16-alpine
COPY --from=build /out/saga-backup /out/saga-restore /usr/local/bin/
RUN mkdir -p /var/lib/saga/backups && chown -R postgres:postgres /var/lib/saga
