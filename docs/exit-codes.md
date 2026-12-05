# Exit ↔ envelope map (SSOT)

**Deny** documenting exit **2** as “input error only”. Exit **2** covers args,
local validation, **and** safe-continue-not-proven refuses (Exact `session_busy`,
`dialogue_unknown`, …).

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
| `missing_telegram_creds` | refused | 2 | both API id+hash unset |
| `missing_telegram_api_id` | refused | 2 | |
| `missing_telegram_api_hash` | refused | 2 | |
| `session_busy` | refused | 2 | safe-continue-not-proven (lock held) |
| `dialogue_unknown` | refused | 2 | safe-continue-not-proven |
| `session_login_not_implemented` | refused | 2 | stub until gotd login |
| `bot_create_not_implemented` | refused | 2 | stub until BotFather dialogue |
| `catalog_run_not_implemented` | refused | 2 | stub until catalog mint |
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
