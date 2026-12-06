# syntax=docker/dockerfile:1

# Stage 1: Build static React + shadcn/ui frontend (always runs natively on build host)
FROM --platform=$BUILDPLATFORM oven/bun:1-alpine AS web-builder
WORKDIR /src/web

COPY web/package.json web/bun.lock* ./
RUN bun install --frozen-lockfile

COPY web/ ./
RUN mkdir -p /src/server/internal/webembed/dist && bun run build

# Stage 2: Build true C SQLite (WAL) static musl Go binary
# Runs in the target-architecture Alpine container so Go and gcc/musl match automatically.
FROM golang:1-alpine AS go-builder
RUN apk add --no-cache gcc musl-dev ca-certificates

WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
COPY --from=web-builder /src/server/internal/webembed/dist ./internal/webembed/dist

ARG VERSION=0.1.0

RUN CGO_ENABLED=1 \
    go build \
      -tags "sqlite_omit_load_extension" \
      -trimpath \
      -ldflags="-s -w -linkmode external -extldflags '-static' -X itmc.se/server/internal/version.Version=${VERSION}" \
      -o /out/itmc-server \
      ./cmd/itmc-server

RUN mkdir -p /out/data /out/config

# Stage 3: Minimal scratch runtime image
FROM scratch

LABEL org.opencontainers.image.source="https://github.com/nixigaj/itmc-infra"
LABEL org.opencontainers.image.description="ITMC — Uppsala IT Minecraft Whitelist Server"
LABEL org.opencontainers.image.licenses="MIT"

COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=go-builder /out/itmc-server /itmc-server
COPY --from=go-builder --chown=65532:65532 /out/data /data
COPY --from=go-builder --chown=65532:65532 /out/config /config

USER 65532:65532
WORKDIR /data
EXPOSE 8080

ENTRYPOINT ["/itmc-server"]
CMD ["-config", "/config/server.toml"]
