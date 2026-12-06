# syntax=docker/dockerfile:1

# Stage 1: Build static React + shadcn/ui frontend (runs natively on build host)
FROM --platform=$BUILDPLATFORM oven/bun:1-alpine AS web-builder
WORKDIR /src/web

COPY web/package.json web/bun.lock* ./
RUN bun install --frozen-lockfile

COPY web/ ./
RUN mkdir -p /src/server/internal/webembed/dist && bun run build

# Stage 2: Cross-compile true C SQLite (WAL) static musl Go binary natively on build host
# Uses zig cc to cross-compile linux/amd64 and linux/arm64 at native speed with zero QEMU.
FROM --platform=$BUILDPLATFORM golang:1-alpine AS go-builder
RUN apk add --no-cache zig ca-certificates

WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download

COPY server/ ./
COPY --from=web-builder /src/server/internal/webembed/dist ./internal/webembed/dist

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=0.4.1

RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/root/.cache/zig \
    set -eu; \
    GO_OS="${TARGETOS:-linux}"; \
    GO_ARCH="${TARGETARCH:-amd64}"; \
    case "${GO_ARCH}" in \
      amd64) ZIG_TARGET="x86_64-linux-musl" ;; \
      arm64) ZIG_TARGET="aarch64-linux-musl" ;; \
      *) echo "Unsupported TARGETARCH: ${GO_ARCH}" >&2; exit 1 ;; \
    esac; \
    CGO_ENABLED=1 \
    GOOS="${GO_OS}" \
    GOARCH="${GO_ARCH}" \
    CC="zig cc -target ${ZIG_TARGET}" \
    CXX="zig c++ -target ${ZIG_TARGET}" \
    go build \
      -tags "sqlite_omit_load_extension" \
      -trimpath \
      -ldflags="-s -w -linkmode external -extldflags '-static' -X itmc.se/server/internal/version.Version=${VERSION}" \
      -o /out/itmc-server \
      ./cmd/itmc-server

RUN mkdir -p /out/data /out/config /out/tmp

# Stage 3: Minimal scratch runtime image
FROM scratch

LABEL org.opencontainers.image.source="https://github.com/nixigaj/itmc-infra"
LABEL org.opencontainers.image.description="ITMC — Uppsala IT Minecraft Whitelist Server"
LABEL org.opencontainers.image.licenses="MIT"

COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=go-builder /out/itmc-server /itmc-server
COPY --from=go-builder --chown=65532:65532 /out/data /data
COPY --from=go-builder --chown=65532:65532 /out/config /config
COPY --from=go-builder --chown=65532:65532 /out/tmp /tmp

USER 65532:65532
WORKDIR /data
EXPOSE 8080

ENTRYPOINT ["/itmc-server"]
CMD ["-config", "/config/server.toml"]
