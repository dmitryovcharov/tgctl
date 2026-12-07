#!/usr/bin/env bash
# Shared Release/verify binary build — Exact CGO_ENABLED=0 + -trimpath +
# ldflags: -s -w (strip) + SemVer/commit -X embeds (release-binary-strip).
# Usage: build-release-binary.sh <out-path> [GOOS] [GOARCH]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

out="${1:-}"
[[ -n "$out" ]] || refuse "missing_out_path"
export GOOS="${2:-$(go env GOOS)}"
export GOARCH="${3:-$(go env GOARCH)}"

"$SCRIPT_DIR/assert-go-toolchain.sh" >/dev/null
ver="$("$SCRIPT_DIR/read-version.sh")"
sha="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
if [[ "$sha" != "unknown" ]]; then
  if ! git diff --quiet 2>/dev/null \
    || ! git diff --cached --quiet 2>/dev/null \
    || [[ -n "$(git ls-files --others --exclude-standard 2>/dev/null)" ]]; then
    sha="${sha}+dirty"
  fi
fi

# Single ldflags SSOT for verify + Release — Deny a second strip-only path.
# -s/-w strip symbol/DWARF tables; -X embeds stay required.
export CGO_ENABLED=0
go build -trimpath \
  -ldflags "-s -w -X tgctl/internal/buildinfo.Version=${ver} -X tgctl/internal/buildinfo.Commit=${sha}" \
  -o "$out" ./cmd/tgctl

echo "ok: built ${out} (${GOOS}/${GOARCH}) version=${ver} commit=${sha}"
