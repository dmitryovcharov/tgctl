#!/usr/bin/env bash
# Release-side pack for one host cell → OUT_DIR (archive + sealed SHA256SUMS).
# Distinct from install-only smoke (Must 2: install Must not rebuild/reseal).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

OUT_DIR="${1:?usage: prepare_current_cell.sh <out-dir>}"
os="${TGCTL_VERIFY_GOOS:-$(go env GOOS)}"
arch="${TGCTL_VERIFY_GOARCH:-$(go env GOARCH)}"
case "$os-$arch" in
  linux-amd64|linux-arm64|darwin-amd64|darwin-arm64|windows-amd64) ;;
  *)
    echo "refuse: ritc_unsupported_host_cell" >&2
    exit 2
    ;;
esac
ver="$(tr -d '[:space:]' <VERSION)"

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/tgctl-prep-current.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT

bash scripts/ci/build-release-binary.sh "$tmpdir/tgctl" "$os" "$arch"
mkdir -p "$tmpdir/dist"
python3 scripts/ci/pack_release.py pack \
  --binary "$tmpdir/tgctl" \
  --version "$ver" \
  --os "$os" \
  --arch "$arch" \
  --out-dir "$tmpdir/dist"

mkdir -p "$OUT_DIR"
# Exact cell composition: only archive + SHA256SUMS (Deny leftover noise).
rm -f "$OUT_DIR"/* 2>/dev/null || true
cp -p "$tmpdir/dist"/*.tar.gz "$OUT_DIR/"
cp -p "$tmpdir/dist/SHA256SUMS" "$OUT_DIR/"

OUT_DIR="$OUT_DIR" VER="$ver" GOOS_CELL="$os" GOARCH_CELL="$arch" python3 - <<'PY'
import os, subprocess, sys
from pathlib import Path
sys.path.insert(0, "scripts/ci")
from thin_cells import (
    assert_current_exact_file_set,
    predeclared_archive_basename,
    write_current_cell_provenance,
)
out = Path(os.environ["OUT_DIR"])
ver = os.environ["VER"]
goos = os.environ["GOOS_CELL"]
goarch = os.environ["GOARCH_CELL"]
expected = predeclared_archive_basename(version=ver, goos=goos, goarch=goarch)
assert_current_exact_file_set(out, expected_basename=expected)
# Sibling provenance — Deny putting identity fields inside Exact cell members.
commit = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
run_id = os.environ.get("GITHUB_RUN_ID", "").strip() or f"local-{commit[:12]}-{os.getpid()}"
pack_job = (
    "release-install-pack"
    if os.environ.get("GITHUB_ACTIONS", "").lower() == "true"
    else "prepare_current_cell.sh"
)
if os.environ.get("GITHUB_ACTIONS", "").lower() == "true":
    commit = os.environ.get("GITHUB_SHA", commit).strip() or commit
prov = Path(os.environ.get("TGCTL_CURRENT_CELL_PROVENANCE", f"{out}.provenance"))
write_current_cell_provenance(
    prov, run_id=run_id, commit_sha=commit, pack_job=pack_job
)
print(f"ok: current cell prepared {expected} provenance={prov}")
PY
