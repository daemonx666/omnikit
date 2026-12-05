# Shared helpers for the release scripts. Source it; do not run it.
set -euo pipefail

RELEASE_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT_DIR=$(cd "$RELEASE_DIR/../.." && pwd)
# shellcheck source=versions.env
source "$RELEASE_DIR/versions.env"

# Downloads and build trees live outside the source tree's normal folders.
WORK_DIR=${WORK_DIR:-$ROOT_DIR/.release-work}
SOURCES_DIR=${SOURCES_DIR:-$WORK_DIR/sources}
mkdir -p "$WORK_DIR" "$SOURCES_DIR"

JOBS=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)

log() { printf '\n==> %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

# fetch <file name> <url> <sha256>: downloads into SOURCES_DIR once and checks the hash.
fetch() {
  local name=$1 url=$2 want=$3 f="$SOURCES_DIR/$1"
  if [ ! -f "$f" ]; then
    log "Downloading $name"
    curl -fL --retry 5 --retry-delay 5 --connect-timeout 30 -o "$f.part" "$url"
    mv "$f.part" "$f"
  fi
  local got
  got=$(sha256 "$f")
  if [ "$got" != "$want" ]; then
    rm -f "$f"
    die "checksum mismatch for $name: got $got, want $want"
  fi
  printf '%s\n' "$f"
}

# unpack <archive> <dir>: extracts a tarball into a fresh dir, dropping the top folder.
unpack() {
  rm -rf "$2"
  mkdir -p "$2"
  tar -xf "$1" -C "$2" --strip-components=1
}

# Version of the app, from frontend/package.json (the single source of truth).
app_version() {
  sed -n 's/^  "version": "\([^"]*\)".*/\1/p' "$ROOT_DIR/frontend/package.json" | head -1
}
