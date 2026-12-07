#!/usr/bin/env bash
# Strict SemVer tag gate for Release. Launch filter `v*` is not sufficient alone.
# Usage: validate-release-tag.sh <tag> [--print-prerelease]
# Env: VERSION_FILE may override path (tests).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
VERSION_FILE="${VERSION_FILE:-${ROOT}/VERSION}"
export VERSION_FILE

# shellcheck source=semver-shape.sh
source "$SCRIPT_DIR/semver-shape.sh"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

tag="${1:-}"
[[ -n "$tag" ]] || refuse "missing_tag"
mode="${2:-}"

# Prefix gate: require leading v (case glob — Explicit, not a literal '*').
case "$tag" in
  v*) ;;
  *) refuse "tag_not_semver" ;;
esac
semver="${tag#v}"
semver_shape_ok "$semver" || refuse "tag_not_semver"

ver="$("$SCRIPT_DIR/read-version.sh")"
[[ "$semver" == "$ver" ]] || refuse "tag_version_mismatch"

prerelease=false
if [[ "$semver" == *-* ]]; then
  prerelease=true
fi

if [[ "$mode" == "--print-prerelease" ]]; then
  printf '%s\n' "$prerelease"
else
  echo "ok: tag ${tag} ≡ VERSION ${ver} (prerelease=${prerelease})"
fi
