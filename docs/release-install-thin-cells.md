# Thin release-install cells

**Release prior** + **Actions/same-run current** + **KNOWN_DIGESTS** in git —
Must-equivalent to Closed `release-artifact-install` without multi-OS archive
matrices in git history.

## Cell roles

| Cell | Source | Notes |
|------|--------|-------|
| **prior** | Pinned GitHub Release (`PRIOR_RELEASE`) | Archive **and** `SHA256SUMS` from the same Release; bind via predeclared basename ↔ pin ↔ unique manifest row ↔ bytes |
| **current** | Same-run pack artifact | Exact file set `{archive, SHA256SUMS}` after path normalization; install consumes with Explicit **pack-supplied sibling** provenance (same run · commit SHA · pack-job) — **Deny** rebuild/reseal · **Deny** env-only self-attestation |
| **evil/** | In-git fixture | Path-escape / prior Exact-untouched without network |

Artifact **modes/mtime/ownership** are not provenance SSOT. Prior live-tree
Exact-untouched after escape refuse still requires **file set + contents**;
dirents/modes only where part of the install contract on the tested OS.

## Tools

- [`fetch_prior_cell.py`](../scripts/ci/fetch_prior_cell.py) — transport + Must 1 bind (`ritc_prior_transport` on fetch failure)
- [`prepare_current_cell.sh`](../scripts/ci/prepare_current_cell.sh) — Release-side pack (outside install-only); writes sibling `*.provenance`
- [`thin_cells.py`](../scripts/ci/thin_cells.py) — prior bind / current exact file-set / provenance bind / no-fat-archive assert
- [`run-release-install-verify.sh`](../scripts/ci/run-release-install-verify.sh) — consume supplied current + fetch prior; **Deny** prepare/pack
- [`verify-release-install.sh`](../scripts/ci/verify-release-install.sh) — install-only; requires `TGCTL_PRIOR_CELL_DIR` + `TGCTL_CURRENT_CELL_DIR` + provenance

Checksums prove **integrity vs the supplied set**, not publisher authenticity
(see `release-artifact-install.md`).
