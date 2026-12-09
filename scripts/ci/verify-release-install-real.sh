#!/usr/bin/env bash
# Real shared-builder archive → staged install → Explicit-path Exact version smoke.
# Invoked from ci.yml release-install (keep workflow YAML short for pack-eof).
#
# Must 4: consume SHA256SUMS sealed by Release-side pack (supplied set) —
# Deny cell-sums / dig / printf / sha256 regenerating the manifest from the
# archive under test inside this install smoke.
# Must 1e: Exact version surface via version --json (Deny grep -F substring).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

ver="$(tr -d '[:space:]' <VERSION)"
os="$(go env GOOS)"
arch="$(go env GOARCH)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/tgctl-rel-real.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

bash scripts/ci/build-release-binary.sh "$tmp/tgctl" "$os" "$arch"
mkdir -p "$tmp/dist"
# pack emits archive + sealed SHA256SUMS (Release-side writer).
python3 scripts/ci/pack_release.py pack \
  --binary "$tmp/tgctl" \
  --version "$ver" \
  --os "$os" \
  --arch "$arch" \
  --out-dir "$tmp/dist"
arc="$(echo "$tmp"/dist/*.tar.gz)"
sums="$tmp/dist/SHA256SUMS"
[[ -f "$sums" ]] || { echo "refuse: sealed_sums_missing" >&2; exit 2; }
# Freeze independently supplied set: install inputs are copies
# (Deny install smoke touching / re-sealing dist/).
supplied="$tmp/supplied"
mkdir -p "$supplied"
cp -p "$arc" "$sums" "$supplied/"
python3 scripts/ci/install_release.py install \
  --archive "$supplied/$(basename "$arc")" \
  --sums "$supplied/SHA256SUMS" \
  --install-root "$tmp/install"
bin="$tmp/install/current/tgctl"
json_out="$("$bin" version --json)"
python3 -c '
import json, sys
d = json.loads(sys.argv[1])
v = sys.argv[2]
assert d.get("version") == v, (d, v)
' "$json_out" "$ver"
echo "verify-release-install-real: ok"
