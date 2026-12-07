# Platform compatibility policy (SSOT)

Operators and CI share one Explicit compatibility matrix for **architectures**,
**minimum OS class**, **filesystems** (session + `file:` sink), and **on-disk /
CLI format** SemVer rules — without inventing new runtime security primitives.

**Machine SSOT:** [`platform-compat-matrix.json`](./platform-compat-matrix.json)
(Exact arches · FS ids · format `schema_version` claims). This page is the human
companion; fixture/`verify-platform-compat-policy` assert both stay aligned with
Release (`pack_release.RELEASE_MATRIX` + `ci.yml` release-build).

**Related:** [windows-session-security.md](./windows-session-security.md) (NT/Win32
threat model) · [semver-policy.md](./semver-policy.md) (product VERSION bumps) ·
[telegram-dialogue-state.md](./telegram-dialogue-state.md) ·
[bot-token-secret-sink.md](./bot-token-secret-sink.md).

## Supported GOOS/GOARCH

| GOOS | GOARCH | Release cell |
|------|--------|--------------|
| linux | amd64 | yes |
| linux | arm64 | yes |
| darwin | amd64 | yes |
| darwin | arm64 | yes |
| windows | amd64 | yes |

**Unsupported (documented Deny):** `windows/arm64` (and any GOOS/GOARCH not in
the table) — **Deny** implying support from adjacent cells. Release matrix arches
Must be ⊆ this table (**Deny** shipping an arch the policy omits).

## Minimum OS class

| GOOS | Minimum class (honest) |
|------|------------------------|
| linux | As exercised by GitHub-hosted ubuntu Release/verify runners — **Deny** claiming every distro/kernel |
| darwin | As exercised by GitHub-hosted macOS Release/verify runners — **Deny** claiming every macOS version |
| windows | Windows 10 / Server 2016+ class as exercised by `windows-latest` — **Deny** claiming every Windows SKU / “any Windows” |

## Filesystems (session + `file:` sink)

| id | GOOS | Disposition |
|----|------|-------------|
| `posix-local-fsync` | linux, darwin | **supported** — local FS with documented fsync durability for journal/session |
| `windows-ntfs` | windows | **supported** — NTFS required for Windows session + `file:` sink contract |
| `windows-non-ntfs` | windows | **unsupported** — Exact refuse (`sink_platform_unsupported` / session unsupported-FS); May be Proven via `TGCTL_WINDOWS_FS_DOUBLE=unsupported` when a non-NTFS volume cannot be mounted |

**Deny** implying “any Windows filesystem” or “any local FS” after Close.

## Format / CLI SemVer (read **and** write)

Product VERSION bumps follow [semver-policy.md](./semver-policy.md). On-disk
formats have their own Exact `schema_version` gates:

| Surface | Current | Rule |
|---------|---------|------|
| Operation journal (NDJSON) | `schema_version=1` | Open/Advance Exact-1 only → refuse unsupported schema — **Deny** older clients silently rewriting newer journals when unknown fields or semantics may be lost |
| `file:` sink result JSON | `schema_version=1` Exact key set | Unknown members or unsupported `schema_version` → `sink_schema_invalid` — **Deny** silent rewrite / idempotency match that drops unknown fields |
| MTProto session file | pinned `gotd/td` storage | **Deny** claiming an independent tgctl session-format SemVer beyond that pin · **Deny** silent cross-major gotd session rewrite without documented bump |

Public CLI flag / envelope breaks follow product SemVer (minor additive · major
breaking) — **Deny** silent format/CLI break without a documented bump rule.

## Machine-checkable claims

- **Arches:** Release/`pack_release` matrix ⊆ documented supported arches; documented
  unsupported arches Must not appear in Release.
- **FS / format:** fixtures prove **accept** of supported claims and **refuse** of
  documented unsupported combos — **Deny** Close that only asserts positive accept.

## Non-goals

New OS ports · formal FS proofs · absolute power-loss durability · inventing new
security primitives · windows/arm64 matrix.
