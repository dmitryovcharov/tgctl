# Operator diagnostics (SSOT)

Refuse/fail paths for **session lock · ACL/permissions · path/reparse ·
filesystem limits · journal schema** expose stable, operator-actionable
diagnostics — without requiring source reading and without becoming a secret
leak or observability stack.

**Machine SSOT:** Go package [`internal/opdiag`](../internal/opdiag) (`Taxonomy`).
This page is the human companion. Fixture `operator-diagnostics` asserts docs ↔
registry ↔ exercised public refuse surfaces stay aligned.

**Related:** [exit-codes.md](./exit-codes.md) ·
[platform-compat-policy.md](./platform-compat-policy.md) ·
[windows-session-security.md](./windows-session-security.md).

## Contract

| Field | Role |
|-------|------|
| `code` | **Script contract** — machine-stable; same value in human and `--json` modes |
| `message` | Human-readable; May change without SemVer bump |
| `retryable` | Safe re-invocation of **this Exact operation in its current durable state** — **not** “the CLI string is runnable again” |
| `data.operation` | Bounded seam label (Prefer `--json`) |
| `data.resource` | Resource class: `session` · `sink` · `journal` · `dialogue` |
| `data.remediation` | Operator next action / Explicit “auto-repair unsafe” |

**Deny** success-looking exits with only free-form stderr · **Deny** treating
`message` as the stable contract · **Deny** mode-dependent code aliases ·
**Deny** stuffing tokens · BotFather bodies · credentials into diagnostics.

### `retryable` semantics

- Unknown / unproven **external** side-effect outcomes (incl. mint send without
  durable success → `dialogue_unknown`) Must **not** set `retryable: true`.
- `retryable: false` Does **not** forbid a Distinct documented recovery procedure.
- Class-only retry hints that ignore operation state are **Deny**.

## Taxonomy (public refuse classes)

Each class has an operator action **or** Explicitly states automatic repair is
unsafe. Codes Match `internal/opdiag.Taxonomy`.

| code | resource | retryable default | operator action (summary) |
|------|----------|-------------------|---------------------------|
| `session_busy` | session | true | Wait / find lock holder; re-invoke same op |
| `session_acl_denied` | session | false | Fix session ACL |
| `sink_acl_denied` | sink | false | Fix sink ACL; retry delivery (not remint) |
| `session_path_unsafe` | session | false | Fix unsafe path components (**auto-repair unsafe**) |
| `session_path_reparse` | session | false | Remove reparse/junction/symlink components |
| `session_path_symlink` | session | false | Replace symlink layout |
| `sink_path_unsafe` | sink | false | Choose safe `file:` path |
| `sink_path_symlink` | sink | false | Remove sink symlink components |
| `session_unsupported_fs` | session | false | Move session to supported FS (Windows: NTFS) |
| `sink_platform_unsupported` | sink | false | Supported FS/platform for `file:` sink |
| `session_corrupt` | session | false | Restore/re-login — **auto-repair unsafe** |
| `journal_schema_unsupported` | journal | false | Matching client / new op — **Deny silent rewrite** |
| `sink_schema_invalid` | sink | false | Do not hand-edit sink JSON |
| `dialogue_unknown` | dialogue | **false** (unproven external) | Manual resolve; **Deny remint** |
| `session_path_hardlink` | session | false | Replace hardlink layout |
| `session_dir_mode` / `session_file_mode` | session | false | Fix modes |
| `session_path_missing` | session | false | Point at allowed parent |
| `sink_worktree_denied` | sink | false | Sink outside denied layout |
| `sink_dest_exists` | sink | false | New dest / no overwrite |
| `journal_torn` | journal | false | Inspect torn journal — **auto-repair unsafe** |
| `journal_unfinished` | journal | false | Resume unfinished `operation_id` |
| `session_lock_canceled` | session | true | Lock wait canceled — re-invoke when ready |
| `operation_canceled` | dialogue | false | Graceful cancel — inspect journal tip |
| `botfather_lost_reply` | dialogue | **false** (unproven external) | Treat as unproven; **Deny remint** |

## Forward registration

**Later** features that introduce new **public** refuse classes Must register
stable `code` · remediation · fixture assert into **this same** taxonomy
(`internal/opdiag` + this page) under the contract above.

Registering those classes is the **owning feature’s** duty — **Deny** freezing
the taxonomy at diagnostics Close while later public refuses ship undocumented.
**Deny** expanding diagnostics implement scope to invent future classes here.

## Non-goals

Full observability / metrics / OTLP · TUI · changing security guarantees ·
inventing new refuse semantics · implementing later features’ refuse classes.
