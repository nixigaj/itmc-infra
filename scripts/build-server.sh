#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ARCH="${1:-$(uname -m)}"

case "$ARCH" in
  x86_64|amd64)
    GOARCH="amd64"
    ZIG_TARGET="x86_64-linux-musl"
    ;;
  aarch64|arm64)
    GOARCH="arm64"
    ZIG_TARGET="aarch64-linux-musl"
    ;;
  *)
    echo "Unsupported architecture: $ARCH (use amd64 or arm64)" >&2
    exit 1
    ;;
esac

GO_BIN="${GO_BIN:-$(command -v go || echo "$ROOT_DIR/.toolchains/go/bin/go")}"
ZIG_BIN="${ZIG_BIN:-$(command -v zig || echo "$ROOT_DIR/.toolchains/zig/zig")}"

HOST_ARCH="$(uname -m)"
HOST_GOARCH="amd64"
if [[ "$HOST_ARCH" == "aarch64" || "$HOST_ARCH" == "arm64" ]]; then
  HOST_GOARCH="arm64"
fi

# Prefer native musl-gcc when building natively on the target arch; otherwise use zig cc for static musl CGO
if [[ "$HOST_GOARCH" == "$GOARCH" ]] && command -v musl-gcc >/dev/null 2>&1; then
  CC_CMD="musl-gcc"
  CXX_CMD="musl-gcc"
elif [[ -x "$ZIG_BIN" ]] || command -v "$ZIG_BIN" >/dev/null 2>&1; then
  CC_CMD="$ZIG_BIN cc -target $ZIG_TARGET"
  CXX_CMD="$ZIG_BIN c++ -target $ZIG_TARGET"
else
  echo "Error: Neither musl-gcc (for native $GOARCH) nor zig was found." >&2
  echo "Install musl-tools (Debian/Ubuntu) / musl-gcc (Fedora/Alpine) or zig to build a static musl CGO binary." >&2
  exit 1
fi

OUT_PATH="$ROOT_DIR/dist/itmc-server-linux-${GOARCH}"
VERSION="${VERSION:-$(tr -d '[:space:]' < "$ROOT_DIR/VERSION" 2>/dev/null || echo "0.1.0")}"
mkdir -p "$ROOT_DIR/dist"

echo "Building static musl binary v${VERSION}: $OUT_PATH (CC=$CC_CMD)"
cd "$ROOT_DIR/server"
CGO_ENABLED=1 \
  GOOS=linux \
  GOARCH="$GOARCH" \
  CC="$CC_CMD" \
  CXX="$CXX_CMD" \
  "$GO_BIN" build \
  -tags "sqlite_omit_load_extension" \
  -trimpath \
  -ldflags="-s -w -linkmode external -extldflags '-static' -X itmc.se/server/internal/version.Version=${VERSION}" \
  -o "$OUT_PATH" \
  ./cmd/itmc-server

ls -lh "$OUT_PATH"
file "$OUT_PATH" || true
