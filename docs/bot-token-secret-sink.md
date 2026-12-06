# Bot token secret sink

Implements Closed `telegram-dialogue-state` delivery (`dialogue.Sink`) for
`file:` and `stdout-json`.

## Kinds

| Spec | Semantics |
|------|-----------|
| `file:<path>` | Idempotent per Exact Result match; atomic no-replace publish |
| `stdout-json` | At-least-once JSON envelope with token in `data` (not safe storage) |

Unknown → Exact `unknown_sink`. Dest comes from the op journal.

## File format (v1)

```json
{"schema_version":1,"operation_id":"…","username":"…","token":"…"}
```

Matching existing = parsed supported-schema payload Exact-equals expected
(including token, compared in memory only). Bare token / unknown schema →
`sink_schema_invalid`. Mismatch → `sink_result_mismatch` (no `--overwrite`).

## Atomic publish

- One open **directory FD** (component walk, `O_NOFOLLOW`) for check+publish.
- Temp basename prefix: **`.tgctl-sink-tmp-`** under dest’s parent.
- Platform no-replace: darwin `RENAME_EXCL` · linux `RENAME_NOREPLACE`.
- Other platforms → `sink_platform_unsupported` (Deny weaker fallback).
- fsync temp + dir; final mode **0600** via `Fchmod` (independent of umask).
- Worktree (ancestor `.git`) → `sink_worktree_denied`.

## stdout-json

- Forces one JSON envelope + newline with token + `operation_id` in `data`.
- Success only `n == len(payload)` **and** `err == nil`.
- stderr disclosure WARN; republish allowed; consumer dedupes by `operation_id`.
- Catalog aggregate uses `secretsink.Collector` — Deny N envelopes from the sink.

## Path resolve

Canonical existing parent + basename; refuse `..` before Clean; logs / error
`message` never contain raw token.
