#!/usr/bin/env bash
# Release publish preflight — tag→SHA + refuse existing Release/assets.
# Re-assert immediately before publish (Deny single early check alone).
#
# Required env:
#   RELEASE_TAG          e.g. v0.1.0
#   EXPECTED_COMMIT_SHA  full git SHA the tag Must point at
# Optional:
#   GITHUB_REPOSITORY    owner/repo (default: from gh)
#   DRY_RUN=1            only with PREFLIGHT_TEST_HARNESS=1 (fixture arg smoke)
#                        — Deny DRY_RUN authorizing a publish path (exit 0 alone).
set -euo pipefail

refuse() {
  echo "refuse: $1" >&2
  exit 2
}

# True when gh/API stderr means Release absent (404 / Not Found).
# Accepts JSON message and ordinary `gh: Not Found (HTTP 404)` diagnostics.
# Deny treating Service Unavailable / auth errors as absence.
release_lookup_is_absent() {
  local err="${1:-}"
  printf '%s' "$err" | grep -Eqi \
    '("message"[[:space:]]*:[[:space:]]*"Not Found"|Not Found \(HTTP 404\)|HTTP[[:space:]]+404)'
}

release_preflight_main() {
  local tag="${RELEASE_TAG:-}"
  local want_sha="${EXPECTED_COMMIT_SHA:-}"
  [[ -n "$tag" ]] || refuse "missing_tag"
  [[ -n "$want_sha" ]] || refuse "missing_expected_sha"
  # Full 40-hex SHA — use grep -E (Deny fragile [[ =~ ]] pack/render misreads).
  printf '%s' "$want_sha" | grep -Eq '^[0-9a-f]{40}$' || refuse "expected_sha_not_full"

  if [[ "${DRY_RUN:-}" == "1" ]]; then
    # Fail-closed: DRY_RUN Must not be a publish-ready success outside the test harness.
    [[ "${PREFLIGHT_TEST_HARNESS:-}" == "1" ]] || refuse "dry_run_forbidden"
    echo "ok: release-preflight dry-run tag=${tag} sha=${want_sha}"
    return 0
  fi

  local repo="${GITHUB_REPOSITORY:-}"
  if [[ -z "$repo" ]]; then
    repo="$(gh repo view --json nameWithOwner -q .nameWithOwner 2>/dev/null || true)"
  fi
  [[ -n "$repo" ]] || refuse "missing_repository"

  # Tag must exist and point at Exact expected commit (Deny Release/assets check alone).
  # One ref read for sha+type — Deny TOCTOU between separate .sha / .type fetches.
  local ref_json tag_sha obj_type
  ref_json="$(gh api "repos/${repo}/git/ref/tags/${tag}")"
  tag_sha="$(printf '%s' "$ref_json" | python3 -c 'import json,sys; print(json.load(sys.stdin)["object"]["sha"])')"
  obj_type="$(printf '%s' "$ref_json" | python3 -c 'import json,sys; print(json.load(sys.stdin)["object"]["type"])')"
  if [[ "$obj_type" == "tag" ]]; then
    # Peel the captured annotated-tag object (not a second live ref read).
    tag_sha="$(gh api "repos/${repo}/git/tags/${tag_sha}" --jq .object.sha)"
  fi
  [[ "$tag_sha" == "$want_sha" ]] || refuse "tag_sha_mismatch have=${tag_sha} want=${want_sha}"

  # Existing Release → Deny silent overwrite.
  local rel_err rel_rc
  set +e
  rel_err="$(gh api "repos/${repo}/releases/tags/${tag}" 2>&1)"
  rel_rc=$?
  set -e
  if [[ $rel_rc -eq 0 ]]; then
    refuse "release_already_exists"
  fi
  if release_lookup_is_absent "$rel_err"; then
    :
  else
    printf '%s\n' "$rel_err" >&2
    refuse "release_lookup_failed"
  fi

  echo "ok: release-preflight tag=${tag} sha=${want_sha}"
}

# Run main only when executed (not when sourced for unit harness).
if [[ "${BASH_SOURCE[0]##*/}" == "${0##*/}" ]]; then
  release_preflight_main
fi
