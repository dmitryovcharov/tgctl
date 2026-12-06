# Single-bot mint integration (v1)

Proves one `tgctl bot create` path: dialogue → `pending_result` → Closed sink →
`completed`, plus named refuses, **without** live Telegram in default CI.

## Dry-run e2e (Must 1)

`--dry-run` with mint flags runs local validation + deterministic plan with
**no** `TELEGRAM_API_*` / session. **Deny** MTProto · BotFather msgs · sink
publish · durable ops/session mutate.

## Refuse / recovery (Must 2)

Exact codes exercised on the CLI mint path:

| Code | Path |
|------|------|
| `username_occupied` | scripted BotFather occupied reply → durable `failed` |
| `botfather_unexpected` / `dialogue_unknown` | unexpected reply → MarkUnproven |
| `session_busy` | live gotd path while session flock held |
| pending redelivery | tip `pending_result` → sink only (**Deny** second `/newbot`) |
| stdout-json at-least-once | sink May republish; consumer dedupes by `operation_id` |

## Live Telegram opt-in (Must 3)

Real gotd BotFather Requires Explicit env:

```bash
TGCTL_LIVE_BOTFATHER=1   # also: true | yes (case-insensitive)
```

Without it → Exact refuse `live_botfather_required`. Default CI **Deny** setting
this env. Test harness inject (`SetTestLiveExchange`) bypasses the gate (no live TG).

**May:** `TGCTL_BOTFATHER_PEER` override (Closed newbot docs).

## Non-goals

Catalog · managed bots · requiring live BotFather in default CI.
