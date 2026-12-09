# Immutable release-install fixtures

**prior/\<os\>_\<arch\>/** — Exact tagged Release **v0.2.2** cells (archive + sealed
`SHA256SUMS`), pinned in `KNOWN_DIGESTS`.

**current/\<os\>_\<arch\>/** — Exact Release **VERSION** cells (archive + sealed
`SHA256SUMS`), pinned in `KNOWN_DIGESTS`. Remint when `VERSION` bumps.

**evil/** — path-escape cell (archive + `SHA256SUMS` both pinned).

`verify-release-install.sh` is **install-only**: verifies pinned digests, copies to a
supplied freeze dir, and runs `install_release` — **Deny** `pack` / `cell-sums` /
resealing in that smoke. Live shared-builder pack remains
`verify-release-install-real.sh`.
