# Bot catalog broadcast (Bot API)

Explicit send/broadcast over Bot API using **Closed mint catalog** bot tokens.
**Distinct** from `catalog run` / BotFather dialogue (Must 1).

## Commands

```
tgctl broadcast send \
  --catalog-execution-id <id> --bot <username> \
  [--token <must-match-catalog>] \
  --dest <chat> [--dest …] --text <msg> [--dry-run] [--json]
```

- Root command: `broadcast` (Deny folding under `catalog`).
- Child: `send` — one text to one or more destinations.
- Token SSOT: resolve from durable tip `bot_tokens` / file sink for that
  `catalog_execution_id` + `--bot`. **Deny** unbound `--token` alone
  (`catalog_token_unbound`).

## Validation (Must 2) + catalog bind

Before any Bot API call:

| refuse | when |
|--------|------|
| `catalog_token_unbound` | `--token` without `--catalog-execution-id` |
| `missing_catalog_execution` | `--catalog-execution-id` absent |
| `missing_catalog_bot` | `--bot` absent |
| `catalog_execution_unknown` | tip missing/unreadable |
| `catalog_execution_not_closed` | tip status ≠ `completed` (Requires Closed mint) |
| `catalog_bot_unknown` | username not in tip |
| `catalog_token_unavailable` | no durable token on tip/file sink |
| `catalog_token_mismatch` | optional `--token` ≠ catalog token |
| `missing_dest` | no `--dest` / blank dest |
| `dest_invalid` | dest not numeric chat id or `@username` (Exact 5–32 excl. `@`) |
| `missing_text` | `--text` absent / blank |

Multi-dest: **all** destinations validated first — any invalid → Exact refuse
exit **2** for the whole invocation (**Deny** partial fan-out as success).

## Dry-run (Must 3)

`--dry-run` → catalog bind + `Prepare` + deterministic JSON plan
(`broadcast_dry_run_plan`). Token appears only as `[redacted]`.
**Deny** Bot API network mutate on dry-run.

## Live

Validates catalog bind then Exact refuses `broadcast_not_implemented`
(Deny silent fake send). Live Bot API wire is a later slice.
