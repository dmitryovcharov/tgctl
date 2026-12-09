# Thin release-install fixtures

**PRIOR_RELEASE** — Exact pinned prior GitHub Release tag (upgrade base).

**KNOWN_DIGESTS** — expected digests for predeclared prior archive basenames +
in-git `evil/` members. **Deny** deriving the expected basename from a downloaded
manifest.

**evil/** — path-escape adversarial cell (stays in git; no network).

**prior/** / **current/** multi-OS `*.tar.gz` matrices are **not** tracked.
Prior comes from `scripts/ci/fetch_prior_cell.py`; current from
`scripts/ci/prepare_current_cell.sh` / CI pack artifact (install-only smoke
consumes supplied dirs only).
