# GitHub Actions CI harden (secure verify + tag Release)

Public sidecar CI contract for least-privilege workflows, shared Go verify/build,
and tagged multi-OS Release archives with `SHA256SUMS`.

## Workflow security SSOT

- Default `permissions: {}`.
- `verify` and `release-build` jobs: Exact `contents: read` only.
- Only `release-publish` gets Exact `contents: write`.
- Every `uses:` Action pinned to a full commit SHA (Deny floating `@vN` alone).
- `actions/checkout` sets `persist-credentials: false` (push creds unused).
- No `pull_request_target`; no repository `secrets.*` injection (Release uses `github.token`).

## Shared build + verify + Go toolchain SSOT

- `go.mod` `toolchain` = Exact CI/local target; `scripts/ci/assert-go-toolchain.sh`
  asserts installed `go env GOVERSION` Exact-matches (Deny ≥-only soft checks).
- `scripts/ci/verify.sh` is the shared gate: `gofmt` · `go vet` · `go test` ·
  Linux amd64 also `go test -race` (Explicit `CGO_ENABLED=1` for race only) ·
  version-surface checks after the shared build.
- Release/local binaries: Exact `CGO_ENABLED=0` · `-trimpath` · same ldflags SemVer embed
  (`scripts/ci/build-release-binary.sh` / `just build`).

## Tagged Release

- `v*` tag push launches Release jobs; first steps Strict-validate SemVer
  `vMAJOR.MINOR.PATCH` (+ optional prerelease) via `scripts/ci/validate-release-tag.sh`.
- `VERSION` must be Exact one SemVer line (+ optional single trailing newline); `.gitattributes`
  pins `VERSION` to `eol=lf` so Windows runners do not get CRLF (`version_file_dirty`).

- Tag without `v` ≡ `VERSION` ≡ embedded CLI version on **every** matrix binary
  (binaries are **run**, not metadata-only inspected).
- Matrix: `linux/darwin` × `amd64/arm64` plus `windows/amd64` on native runners.
- Windows archive member is Exact `tgctl.exe` (unix members remain `tgctl`).
- Windows session/file-sink seams Explicit-refuse (`session_unsupported_windows` /
  `sink_platform_unsupported`) — Release Close is binary+pack readiness, **not**
  full Windows openat/flock session-security parity.
- Archives: deterministic `tgctl_<VERSION>_<os>_<arch>.tar.gz` + `SHA256SUMS`
  (`scripts/ci/pack_release.py`) — checksums Exact-match archive bytes; re-verified
  immediately before publish.
- Publish preflight (`scripts/ci/release-preflight.sh`): tag→commit SHA + Deny existing
  Release for the tag; re-asserted at publish boundary.
- Concurrency group `release-${{ github.ref }}` with `cancel-in-progress: false`.

## Local parity

```bash
just assert-toolchain
just verify          # scripts/ci/verify.sh — no GitHub Actions required
just build           # CGO_ENABLED=0 -trimpath + ldflags
```

Network May populate the Go module cache; once cached, verify Can run offline.

## Admin controls (outside workflow YAML)

Prefer **both** GitHub Tag Ruleset (block force-move/delete of `v*` tags) **and**
Immutable Releases (protect published Release+assets+linked tag) on the canonical
public repo. These are org/repo admin controls — Distinct from CI YAML.

Close of this feature does **not** require enabling them on every fork.

Repeatable recipes (review before apply):

```bash
bash scripts/ci/enable-release-protections.gh.sh owner/repo
```

## Non-goals

GitLab CI · rust SBOM/SLSA/cosign · GHCR Packages · Dependabot as Close ·
signed/cosign releases · bit-identical cross-host hermetic builds beyond documented
flags/mtime/gzip pins · custom immutability plane duplicating Immutable Releases.
