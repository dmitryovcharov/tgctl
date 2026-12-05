# SemVer policy (tgctl)

**SSOT file:** [`VERSION`](../VERSION) at module root (Exact SemVer string, no `v` prefix).

## Bootstrap

Close of `cli-semver-embed` sets initial SemVer **`0.1.0`**.

## Later feature Closes

Bump in the **same merge/land as the feature Close**:

| Change class | Bump |
|--------------|------|
| Default / bugfix / internal with **public** behavior change | **patch** |
| Additive public CLI / contract | **minor** |
| Breaking envelope / exit / sink contract | **major** |

**Deny** Close with unchanged SemVer when public CLI/help/contract changed.

Internal-only changes with **no** public behavior change → bump **not** required.

## Build metadata (not SemVer)

Git commit / `+dirty` are **build metadata** injected via `-ldflags` into
`internal/buildinfo.Commit` — **not** part of SemVer. Dirty worktree → Prefer
`+dirty` suffix on the short SHA (or refuse a release build Explicitly).
