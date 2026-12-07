#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

SERVER_ONLY=false
RAW_VER=""

for arg in "$@"; do
  case "$arg" in
    --server-only|--no-mods)
      SERVER_ONLY=true
      ;;
    -h|--help)
      echo "Usage: $0 <version> [--server-only]"
      echo "  e.g. $0 0.4.3 --server-only   (updates server/container tag only, skips MC mod JARs & GH release)"
      echo "  e.g. $0 0.5.0                 (full release: server container + 4 MC mod JARs + GH release)"
      exit 0
      ;;
    *)
      if [[ -z "$RAW_VER" ]]; then
        RAW_VER="$arg"
      else
        echo "Error: unexpected argument '$arg'" >&2
        exit 1
      fi
      ;;
  esac
done

if [[ -z "$RAW_VER" ]]; then
  echo "Usage: $0 <version> [--server-only]" >&2
  exit 1
fi

VER="${RAW_VER#v}"

if [[ ! "$VER" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][A-Za-z0-9.]+)?$ ]]; then
  echo "Error: invalid version '$RAW_VER' (expected semver like 0.4.3)" >&2
  exit 1
fi

if ! command -v git >/dev/null 2>&1; then
  echo "Error: 'git' is required on PATH." >&2
  exit 1
fi

if [[ "$SERVER_ONLY" == "false" ]]; then
  if ! command -v gh >/dev/null 2>&1; then
    echo "Error: 'gh' is required on PATH for full releases (or pass --server-only)." >&2
    exit 1
  fi
  if ! gh auth status >/dev/null 2>&1; then
    echo "Error: gh CLI is not authenticated. Run 'gh auth login' first." >&2
    exit 1
  fi
fi

if git rev-parse -q --verify "refs/tags/$VER" >/dev/null; then
  echo "Error: git tag '$VER' already exists." >&2
  exit 1
fi

echo "==> Updating server version files to $VER"
printf '%s\n' "$VER" > VERSION
sed -i -E "s|^var Version = \".*\"|var Version = \"${VER}\"|" server/internal/version/version.go
sed -i -E "s|^ARG VERSION=.*|ARG VERSION=${VER}|" Containerfile

FILES_TO_ADD=(
  VERSION
  server/internal/version/version.go
  Containerfile
)

if [[ "$SERVER_ONLY" == "false" ]]; then
  echo "==> Updating MC mod version files to $VER"
  sed -i -E "s|^mod_version=.*|mod_version=${VER}|" mod/mc-1.21.1/gradle.properties
  sed -i -E "s|^mod_version=.*|mod_version=${VER}|" mod/mc-26.3/gradle.properties
  FILES_TO_ADD+=(
    mod/mc-1.21.1/gradle.properties
    mod/mc-26.3/gradle.properties
  )
fi

echo "==> Committing version bump, tagging $VER, and pushing"
git add "${FILES_TO_ADD[@]}"
git commit -m "Release $VER"
git tag -a "$VER" -m "Release $VER"
git push
git push origin "$VER"

if [[ "$SERVER_ONLY" == "true" ]]; then
  echo "==> Done! Tag $VER pushed (GHCR container build triggered; MC mod JARs skipped)."
  exit 0
fi

echo "==> Rebuilding Minecraft mods for v$VER (1.21.1 & 26.3, Fabric & NeoForge)"
GRADLE_BIN="${GRADLE_BIN:-$(command -v gradle || echo "$ROOT_DIR/.toolchains/gradle/bin/gradle")}"
JDK21_HOME="${JDK21_HOME:-$ROOT_DIR/.toolchains/jdk21}"
JDK25_HOME="${JDK25_HOME:-$ROOT_DIR/.toolchains/jdk25}"

GRADLE_JAVA_ARGS=()
if [[ -d "$JDK25_HOME" ]]; then
  export JAVA_HOME="$JDK25_HOME"
fi
if [[ -d "$JDK21_HOME" && -d "$JDK25_HOME" ]]; then
  GRADLE_JAVA_ARGS+=(
    "-Porg.gradle.java.installations.paths=${JDK21_HOME},${JDK25_HOME}"
    "-Porg.gradle.java.installations.auto-detect=false"
  )
fi

mkdir -p "$ROOT_DIR/dist/mods"
rm -f "$ROOT_DIR/dist/mods/itmc-whitelist-"*.jar

(
  cd "$ROOT_DIR/mod/mc-1.21.1"
  "$GRADLE_BIN" :fabric:build :neoforge:build --no-daemon \
    "-Pmod_version=$VER" \
    "${GRADLE_JAVA_ARGS[@]}"
)
cp "$ROOT_DIR/mod/mc-1.21.1/fabric/build/libs/itmc-whitelist-${VER}+mc1.21.1-fabric.jar" "$ROOT_DIR/dist/mods/"
cp "$ROOT_DIR/mod/mc-1.21.1/neoforge/build/libs/itmc-whitelist-${VER}+mc1.21.1-neoforge.jar" "$ROOT_DIR/dist/mods/"

(
  cd "$ROOT_DIR/mod/mc-26.3"
  "$GRADLE_BIN" :fabric:build :neoforge:build --no-daemon \
    "-Pmod_version=$VER" \
    "${GRADLE_JAVA_ARGS[@]}"
)
cp "$ROOT_DIR/mod/mc-26.3/fabric/build/libs/itmc-whitelist-${VER}+mc26.3-fabric.jar" "$ROOT_DIR/dist/mods/"
cp "$ROOT_DIR/mod/mc-26.3/neoforge/build/libs/itmc-whitelist-${VER}+mc26.3-neoforge.jar" "$ROOT_DIR/dist/mods/"

JARS=(
  "$ROOT_DIR/dist/mods/itmc-whitelist-${VER}+mc1.21.1-fabric.jar"
  "$ROOT_DIR/dist/mods/itmc-whitelist-${VER}+mc1.21.1-neoforge.jar"
  "$ROOT_DIR/dist/mods/itmc-whitelist-${VER}+mc26.3-fabric.jar"
  "$ROOT_DIR/dist/mods/itmc-whitelist-${VER}+mc26.3-neoforge.jar"
)

echo "==> Creating GitHub Release $VER with 4 mod JARs"
gh release create "$VER" \
  --title "v$VER" \
  --generate-notes \
  "${JARS[@]}"

echo "==> Done! Release v$VER published and GHCR container build triggered."
