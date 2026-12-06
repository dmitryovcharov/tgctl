# Telegram dialogue state (v1)

Durable **operation journal** + **update inbox** own BotFather mint progress.
`operation_id` is internal only — Telegram bind uses peer + message IDs.

## Exact states

`idle` · `send_pending` · `await_name` · `await_username` · `pending_result` · `completed` · `dialogue_unknown` · `failed`

**Deny** open `await_*` family / undocumented journal values / skipping durable `idle`.

## Transitions (v1)

| From | To | Gate |
|------|-----|------|
| (none) | `idle` | Create only |
| `idle` | `send_pending` | First send intent persisted |
| `send_pending` | `await_name` / `await_username` / `pending_result` / `dialogue_unknown` / `failed` | Proven dialogue step or terminal |
| `await_name` | `await_username` / `dialogue_unknown` / `failed` | |
| `await_username` | `pending_result` / `dialogue_unknown` / `failed` | |
| `pending_result` | `completed` / `dialogue_unknown` | After sink delivery success / unproven |
| `dialogue_unknown` | `failed` / `completed` | **Manual** resolve only |
| `failed` / `completed` | — | Terminal for that `operation_id` |

## Journal durability (POSIX)

- Parent dir mode Exact **0700**; journal file Exact **0600**.
- Commit = write + `fsync` file + `fsync` parent dir.
- Format: NDJSON records (`schema_version=1`); tip = last intact line.
- Torn/partial last line → keep prior tip; further Advance → Exact `journal_torn` until manual resolve.
- Unsupported durability platform → refuse Open/Advance (`journal_durability_unsupported`).

## Send intent

Immutable tuple `{peer, message, random_id, operation_id, step}` (+ optional `message_id` / `rpc_started`).
`random_id` is unique **per account** across intents via durable `AccountRandomIDs` registry keyed by Exact intent fingerprint (**Deny** same-id different step/op; identical intent retry idempotent).
`BeginSend` durable-stores the intent on the journal tip before network (`idle`→`send_pending`).
`BindOutbound` binds Exact intent on `await_name`|`await_username` before those steps' network send (replaces prior step intent after Reserve; SameTuple idempotent).
After restart in `send_pending`|`await_*`: Exact stored tuple Must match; `outcomeKnown=false` → `dialogue_unknown`.
Proven not-started → `Journal.ResumeSend` authorizes **once** and durable-sets `RPCStarted` (free `ResumeSend` refuses unmarked first-start — Deny repeated nil). Already-started → identical tuple retry only.

## Inbox (Closed spike)

Receive → durable Append → **only then** cursor advance → idempotent process → op-journal → inbox done.
`StopOnApplyError=true`. Persist `random_id→message_id`. BotFather-private update types: private-chat message updates from the BotFather peer only (Exact peer bind — Deny text-only).

## Delivery contract

`pending_result` Must be durable before any sink `Deliver`. Sink bytes land in a later feature; this package owns the interface + `completed` recording.

While tip is `pending_result`, journal record Must carry durable `pending` `{operation_id, username, token}` so delivery-only retry survives restart (**Deny** memory-only token). After successful `Deliver` → `completed`, tip clears `pending` (prior NDJSON lines may still hold the secret under Exact 0600).
