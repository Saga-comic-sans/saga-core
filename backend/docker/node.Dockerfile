# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/node ./cmd/node
RUN mkdir -p /out/files /out/cluster /out/fl

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/node /node
COPY --from=build --chown=nonroot:nonroot /out/files /data/files
COPY --from=build --chown=nonroot:nonroot /out/cluster /var/lib/saga/cluster
COPY --from=build --chown=nonroot:nonroot /out/fl /data/fl
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=5s --timeout=3s --retries=10 CMD ["/node", "healthcheck"]
ENTRYPOINT ["/node"]
