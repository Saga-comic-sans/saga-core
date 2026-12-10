# syntax=docker/dockerfile:1
# Build context: repo root.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pd ./cmd/pd
# Pre-create the data dir owned by nonroot: Docker copies this ownership into
# a fresh named volume mounted at /data (the future Raft WAL + snapshots).
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/pd /pd
COPY --from=build --chown=65532:65532 /out/data /data
ENV PD_DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 7080
USER nonroot:nonroot
HEALTHCHECK --interval=5s --timeout=3s --retries=10 CMD ["/pd", "healthcheck"]
ENTRYPOINT ["/pd"]
