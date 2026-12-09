# Release artifact install and upgrade

Operators and CI install **published-shaped** archives (Release `tgctl_<ver>_<os>_<arch>.tar.gz`
+ same-Release `SHA256SUMS`) via staged safe extraction — Distinct from in-tree
`go build` smoke and Distinct from a full install-script product.

**Tooling SSOT:** [`scripts/ci/install_release.py`](../scripts/ci/install_release.py)
(`install` · `verify-digest`). Pack/sums remain [`pack_release.py`](../scripts/ci/pack_release.py)
(`pack` seals one-OS `SHA256SUMS` · full-matrix `sha256sums` · fixture `cell-sums` ·
`verify-sums`). Install/smoke scripts Must consume a **sealed** `SHA256SUMS` from
Release-side `pack` / publish (or fixture `cell-sums`) — **Deny** regenerating the
manifest from the archive under test via `cell-sums` / dig / printf in the install
smoke path.

## Exact install sequence (Must 1)

Inside an isolated install root:

1. **Verify digest** of the archive against the supplied same-Release `SHA256SUMS`
   **before** any unpack (`verify-digest` / start of `install`).
2. **Extract into Distinct staging** (`install-root/.staging-<nonce>/`) — never
   unpack in-place over `install-root/current/`.
3. **Reject unsafe members:** absolute paths · `..` traversal · symlink · hardlink
   (Prefer reject-all links when Release layout is a single binary file).
4. **Switch** only after successful extract: previous `current/` → `prior/` (if any),
   staging → `current/`.
5. **Failure before switch** leaves the prior `current/` **untouched** (staging removed).

Then invoke the unpacked binary by **Explicit absolute path** under `current/`
(Deny PATH / in-tree binary as proof). Version surface Must match the archive’s
Release VERSION (embedded SemVer from the shared Release builder).

## Isolation (Must 2)

Fixtures and CI gates use a temporary install root and the Explicit
`current/tgctl` (or `tgctl.exe`) path. **Deny** mutating the runner’s system install
or greening when an accidental in-tree binary runs.

## Upgrade (Must 3)

Install a **prior** supported archive with Explicit provenance (tagged Release
artifact **or** immutable fixture artifact with known digest — Prefer pinned
`fixtures/release-install/prior/<os>_<arch>/` v0.2.2 cells), then run the same
staging sequence with the **current** `VERSION` archive. Re-running upgrade Must
not leave a corrupted install root. **Deny** same-version-only re-extract as
upgrade proof · **Deny** floating “latest prior” bases · **Deny** packing the
current build under a prior version label as provenance.

## Checksum = integrity, not authenticity (Must 4)

`SHA256SUMS` + archives Must come from the **same Exact Release artifact set**.
Verification proves **integrity vs the supplied set**, **not publisher authenticity**.
**Deny** install-without-verify · **Deny** regenerating the manifest from the archive
under test · **Deny** positioning SHA256SUMS alone as protection against a compromised
Release pipeline. Signing / SLSA / cosign remain Non-goals.

## Upgrade data compatibility (Must 5)

The **prior supported binary** Must create the durable journal (or Equivalent
state); after upgrade, the **current Release binary** Must **non-destructively**
open that state for a documented safe inspect (Prefer `bot create --operation-id …`
resume through the dialogue journal parser). Proof Must distinguish a real tip
read (Prefer `resume_mismatch` on deliberate arg mismatch) from a path that never
opens the journal — **Deny** treating `missing_telegram_creds` alone as sufficient ·
**Deny** `--version`-only · **Deny** copying a pre-baked journal as creation
provenance · **Deny** shell-script grep doubles. Unknown journal fields Must
survive inspect (Closed [`platform-compat-policy.md`](./platform-compat-policy.md)).
Read compatibility is Distinct from write compatibility; re-open by the prior
binary after a newer write is Required **only** when that policy Explicitly allows
that downgrade/read-back path. This feature Does **not** mandate full downgrade
write compatibility.

## Layout

```
install-root/
  current/tgctl          # live
  prior/tgctl            # previous live after upgrade (optional)
  .staging-<nonce>/      # ephemeral; absent after success/fail cleanup
```

## Non-goals

Code-signing/notarization · brew/choco/winget as Close · SLSA/cosign · shipping a
full install script as Close · full install-script failure-atomicity · claiming
authenticity from checksum alone.
