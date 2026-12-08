# Exit ↔ envelope map (SSOT)

**Deny** documenting exit **2** as “input error only”. Exit **2** covers args,
local validation, **and** safe-continue-not-proven refuses (Exact `session_busy`,
`dialogue_unknown`, …).

Operator-facing path/lock/ACL/FS/journal refuse **codes**, remediation, and
`retryable` semantics: [operator-diagnostics.md](./operator-diagnostics.md)
(`internal/opdiag` Taxonomy).

| exit | status | class |
|------|--------|-------|
| **0** | `success` | success |
| **1** | `failed` | internal error / invariant breach |
| **2** | `refused` | args · local validation · safe-continue-not-proven |
| **3** | `failed` | Telegram / network / external service |

## Stable `code` → exit class

| code | status | exit | notes |
|------|--------|------|-------|
| `dry_run_plan` | success | 0 | local dry-run plan OK |
| `invalid_args` | refused | 2 | missing/illegal flags or args |
| `unknown_sink` | refused | 2 | sink not in `{file:…, stdout-json}` |
| `missing_sink` | refused | 2 | catalog row lacks sink and no `--sink-template` |
| `sink_xor_violation` | refused | 2 | `--sink-template` mixed with per-row `sink` |
| `catalog_unknown_key` | refused | 2 | unknown catalog JSON key |
| `sink_template_invalid` | refused | 2 | undocumented `--sink-template` placeholder |
| `sink_duplicate_file` | refused | 2 | two rows resolve to same normalized `file:` |
| `username_duplicate` | refused | 2 | duplicate normalized catalog usernames |
| `name_invalid` | refused | 2 | empty/illegal catalog row name |
| `catalog_fingerprint_mismatch` | refused | 2 | unfinished execution fingerprint mismatch |
| `catalog_unfinished` | refused | 2 | `--new-execution` blocked by unfinished/`dialogue_unknown` |
| `mint_not_delivery` | refused | 2 | mint-done ≠ delivery-done |
| `collector_stdout_forbidden` | refused | 2 | catalog Collector must not print N envelopes |
| `missing_telegram_creds` | refused | 2 | both API id+hash unset |
| `missing_telegram_api_id` | refused | 2 | |
| `missing_telegram_api_hash` | refused | 2 | |
| `session_busy` | refused | 2 | safe-continue-not-proven (lock held) |
| `session_lock_canceled` | refused | 2 | lock wait canceled via context |
| `operation_canceled` | refused | 2 | graceful SIGINT/SIGTERM (or Equivalent) cancel |
| `botfather_lost_reply` | refused | 2 | fake/model: external accept, reply lost |
| `dialogue_unknown` | refused | 2 | safe-continue-not-proven |
| `session_login_not_implemented` | refused | 2 | stub until gotd login |
| `bot_create_not_implemented` | refused | 2 | stub until BotFather dialogue |
| `catalog_completed` | success | 0 | live catalog sequential mint done |
| `catalog_tip_unreadable` | refused | 2 | corrupt/missing catalog tip (unproven) |
| `catalog_resume_ambiguous` | refused | 2 | multiple unfinished catalog tips |
| `catalog_remint_denied` | refused | 2 | prior successful mint still in new catalog |
| `catalog_new_execution_required` | refused | 2 | need Explicit `--new-execution` after prior tip |
| `catalog_sink_plan_mismatch` | refused | 2 | unfinished tip sink_plan ≠ preflight |
| `catalog_publish_failed` | refused | 2 | aggregate stdout short-write / torn / err |
| `missing_bot_token` | refused | 2 | broadcast token blank (shape helper) |
| `bot_token_invalid` | refused | 2 | broadcast token shape invalid |
| `catalog_token_unbound` | refused | 2 | `--token` without catalog execution bind |
| `missing_catalog_execution` | refused | 2 | broadcast missing `--catalog-execution-id` |
| `missing_catalog_bot` | refused | 2 | broadcast missing `--bot` |
| `catalog_execution_unknown` | refused | 2 | catalog tip missing/unreadable |
| `catalog_execution_not_closed` | refused | 2 | broadcast tip not completed (Closed mint) |
| `catalog_bot_unknown` | refused | 2 | `--bot` not in catalog tip |
| `catalog_token_unavailable` | refused | 2 | no durable catalog token for bot |
| `catalog_token_mismatch` | refused | 2 | `--token` ≠ catalog-bound token |
| `missing_dest` | refused | 2 | broadcast `--dest` missing/blank |
| `dest_invalid` | refused | 2 | broadcast destination shape invalid |
| `missing_text` | refused | 2 | broadcast `--text` missing/blank |
| `broadcast_dry_run_plan` | success | 0 | broadcast dry-run plan OK |
| `broadcast_not_implemented` | refused | 2 | live Bot API send not wired yet |
| `manager_cannot_manage_bots` | refused | 2 | managed create without proven can_manage_bots |
| `manager_capability_self_assert` | refused | 2 | `--can-manage-bots` caller self-assertion Denied |
| `missing_name` | refused | 2 | managed create `--name` missing |
| `missing_username` | refused | 2 | managed create `--username` missing |
| `managed_dry_run_plan` | success | 0 | managed create dry-run plan OK |
| `managed_bots_not_implemented` | refused | 2 | managed MTProto create not wired yet |
| `live_botfather_required` | refused | 2 | live BotFather without Explicit opt-in |
| `envelope_invariant` | failed | 1 | internal envelope construction breach |
| `telegram_rpc` | failed | 3 | external Telegram RPC |
| `telegram_flood` | failed | 3 | external flood/wait |
| `network_error` | failed | 3 | transport |
| `external_service` | failed | 3 | other external dependency |

## Format vs sink roles

- **`--json`**: ordinary CLI envelope JSON on **stdout**; diagnostics/WARN → **stderr only**.
- **`file:` sink**: CLI envelope **without** token in `data`.
- **`stdout-json` sink** (single `bot create`): forces exactly one JSON envelope with
  token in `data` + required `operation_id`, **independent of `--json`**; stderr
  disclosure WARN; republish after crash allowed (**at-least-once**); consumer
  dedupes by `operation_id`.
  **Deny** naming this exactly-once or safe-storage.
