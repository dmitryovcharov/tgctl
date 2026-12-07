#!/usr/bin/env bash
# Optional IaC-ish recipes for Tag Ruleset + Immutable Releases on the canonical public repo.
# Close of github-actions-ci-harden does NOT require enabling on every fork.
# Requires: gh auth with admin:repo scope. Review before apply.
set -euo pipefail

repo="${1:-${GITHUB_REPOSITORY:-}}"
[[ -n "$repo" ]] || {
  echo "usage: $0 owner/repo" >&2
  exit 2
}

echo "# Tag Ruleset (block force-move/delete of v* tags) — review then apply:"
cat <<EOF
gh api --method POST "repos/${repo}/rulesets" \\
  -f name='tgctl-release-tags' \\
  -f target='tag' \\
  -f enforcement='active' \\
  -f 'conditions[ref_name][include][]=refs/tags/v*' \\
  -f 'rules[][type]=update' \\
  -f 'rules[][type]=deletion'
EOF

echo
echo "# Immutable Releases (GA) — protect published Release+assets+linked tag after create:"
cat <<EOF
gh api --method PATCH "repos/${repo}" \\
  -f has_immutable_releases=true
# If the field name differs on your API version, Prefer GitHub docs for Immutable Releases
# and re-apply via the same script once the Exact field is confirmed.
EOF

echo
echo "ok: printed recipes for ${repo} (not applied)"
