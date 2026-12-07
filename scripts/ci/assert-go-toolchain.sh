#!/usr/bin/env bash
# Exact Go toolchain assert — Must match go.mod `toolchain` (Deny ≥-only soft pin).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

# Parse `toolchain goX.Y.Z` — field 2 is Exact version token (no glob / literal-*).
want="$(awk '
  /^toolchain[[:space:]]+go[0-9]+(\.[0-9]+)+([[:space:]]+|$)/ {
    print $2
    exit
  }
' go.mod)"
[[ -n "$want" ]] || refuse "missing_toolchain_directive"

have="$(go env GOVERSION)"
# GOVERSION is like go1.27.4; also accept bare 1.27.4 from some wrappers.
if [[ "$have" != "$want" && "$have" != "${want#go}" && "go${have}" != "$want" ]]; then
  refuse "ci_go_mismatch have=${have} want=${want}"
fi

echo "ok: go toolchain Exact ${want}"
