#!/usr/bin/env bash
# VERSION SSOT shape: Exact one SemVer line + optional single trailing newline.
# Prints the SemVer on stdout. Refuse dirty shape / non-SemVer prerelease.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
VERSION_FILE="${VERSION_FILE:-${ROOT}/VERSION}"

# shellcheck source=semver-shape.sh
source "$SCRIPT_DIR/semver-shape.sh"

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

[[ -f "$VERSION_FILE" ]] || refuse "missing_version_file"

# Preserve Exact trailing newlines — command substitution alone strips them all.
raw="$(cat "$VERSION_FILE"; printf x)"
raw="${raw%x}"

if [[ "$raw" == *$'\r'* ]]; then
  refuse "version_file_dirty"
fi

# Exact: body with zero or one trailing \n — Deny two+ trailing newlines / mid newlines.
if [[ "$raw" == *$'\n'* ]]; then
  body="${raw%$'\n'}"
  # After stripping Exactly one trailing newline, body Must not contain newline
  # and raw Must equal body+$'\n' (Deny \n\n collapse / internal newlines).
  if [[ "$body" == *$'\n'* ]]; then
    refuse "version_file_dirty"
  fi
  if [[ "$raw" != "${body}"$'\n' ]]; then
    refuse "version_file_dirty"
  fi
else
  body="$raw"
fi

[[ -n "$body" ]] || refuse "empty_version_file"
[[ "$body" != *[[:space:]]* ]] || refuse "version_file_dirty"
semver_shape_ok "$body" || refuse "version_file_dirty"

printf '%s\n' "$body"
