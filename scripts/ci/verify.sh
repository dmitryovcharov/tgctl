#!/usr/bin/env bash
# Shared verify gate — local Just and CI Must share this path (Deny CI-only scripts).
# Network May populate module cache; once cached, runs offline.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

"$SCRIPT_DIR/assert-go-toolchain.sh"

# gofmt — Deny dirty formatting as green.
fmt_out="$(gofmt -l .)"
if [[ -n "$fmt_out" ]]; then
  echo "$fmt_out" >&2
  refuse "gofmt_dirty"
fi

go vet ./...

go test ./...

# Linux amd64: Exact race — Explicit CGO for this step only (release builds stay CGO_ENABLED=0).
# Deny silent skip on the required platform.
os="$(uname -s)"
arch="$(uname -m)"
if [[ "$os" == Linux && ( "$arch" == x86_64 || "$arch" == amd64 ) ]]; then
  CGO_ENABLED=1 go test -race ./...
elif [[ "${REQUIRE_RACE:-}" == "1" ]]; then
  refuse "race_silently_skipped"
fi

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
"$SCRIPT_DIR/build-release-binary.sh" "$tmp"
ver="$("$SCRIPT_DIR/read-version.sh")"
sha="$(git rev-parse --short HEAD)"
if ! git diff --quiet 2>/dev/null \
  || ! git diff --cached --quiet 2>/dev/null \
  || [[ -n "$(git ls-files --others --exclude-standard 2>/dev/null)" ]]; then
  sha="${sha}+dirty"
fi

# Capture output + exit separately — Deny echo "$(cmd)" masking nonzero exit.
set +e
out="$("$tmp" version 2>&1)"
out_rc=$?
set -e
[[ $out_rc -eq 0 ]] || refuse "version_surface_exit"
[[ "$out" == "tgctl ${ver} (${sha})" ]] || refuse "version_surface_mismatch"

set +e
json_out="$("$tmp" version --json 2>&1)"
json_rc=$?
set -e
[[ $json_rc -eq 0 ]] || refuse "json_version_exit"
# Exact JSON field equality — Deny grep -F substring (version vs version-evil).
python3 -c 'import json,sys; d=json.loads(sys.argv[1]); v=sys.argv[2]; c=sys.argv[3];
assert d.get("version")==v and d.get("commit")==c, d' "$json_out" "$ver" "$sha" \
  || refuse "json_version_mismatch"

set +e
vflag="$("$tmp" --version 2>&1)"
vflag_rc=$?
set -e
[[ $vflag_rc -eq 0 ]] || refuse "version_flag_exit"
[[ "$vflag" == "${ver} (${sha})" ]] || refuse "version_flag_mismatch"

echo "ok: verify (${ver} · ${sha})"
