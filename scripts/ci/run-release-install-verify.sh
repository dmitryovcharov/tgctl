#!/usr/bin/env bash
# Install-only orchestrator: consume supplied current cell + fetch prior, then verify.
# Must 2: Deny rebuilding/resealing current here — prepare_current_cell is Distinct.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

# Self-deny remint invokes (pattern split so this deny line is not itself a hit).
_p1='prepare_current' _p2='_cell.sh'
_b1='build-release' _b2='-binary.sh'
_re="${_p1}${_p2}|scripts/ci/${_b1}${_b2}|pack_release\.py[[:space:]]+pack|[[:space:]]cell-sums[[:space:]]"
! grep -E -v '^[[:space:]]*#' "$0" | grep -E -q "${_re}" \
  || refuse "ritc_install_rebuilt_current"
unset _p1 _p2 _b1 _b2 _re

os="${TGCTL_VERIFY_GOOS:-$(go env GOOS)}"
arch="${TGCTL_VERIFY_GOARCH:-$(go env GOARCH)}"
case "$os-$arch" in
  linux-amd64|linux-arm64|darwin-amd64|darwin-arm64|windows-amd64) ;;
  *) refuse "ritc_unsupported_host_cell" ;;
esac
export TGCTL_VERIFY_GOOS="$os" TGCTL_VERIFY_GOARCH="$arch"

current="${TGCTL_CURRENT_CELL_DIR:-}"
[[ -n "$current" && -d "$current" ]] || refuse "ritc_current_cell_missing"

# Provenance lives outside Exact {archive,SHA256SUMS} — pack-supplied sibling file Required
# (Deny env-only self-attestation).
prov="${TGCTL_CURRENT_CELL_PROVENANCE:-${current}.provenance}"
[[ -f "$prov" ]] || refuse "ritc_current_provenance_missing"
export TGCTL_CURRENT_CELL_PROVENANCE="$prov"
python3 - "$prov" <<'PY'
import sys
from pathlib import Path
sys.path.insert(0, "scripts/ci")
from thin_cells import bind_current_cell_provenance
bind_current_cell_provenance(provenance_path=Path(sys.argv[1]))
print("ok: current cell provenance bound (pack-supplied sibling)")
PY

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/tgctl-ritc-run.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT

prior="$tmpdir/prior"
mkdir -p "$prior"

echo "ritc: fetch prior cell (GitHub Release)"
python3 scripts/ci/fetch_prior_cell.py \
  --fixtures fixtures/release-install \
  --out "$prior" \
  --os "$os" \
  --arch "$arch"

export TGCTL_PRIOR_CELL_DIR="$prior" TGCTL_CURRENT_CELL_DIR="$current"
bash scripts/ci/verify-release-install.sh
