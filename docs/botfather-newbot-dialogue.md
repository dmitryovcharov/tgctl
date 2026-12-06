# BotFather /newbot dialogue (v1)

`tgctl bot create` local validation, resume-key SSOT, `--dry-run` plan, and live
Closed dialogue → sink → `completed` (`Session.Drive` + gotd/`ScriptedExchange`).

## Local username (Must 1)

Checks **only**: length **5–32**, charset **`[A-Za-z0-9_]`**, suffix **`bot`** (ASCII case-insensitive).  
Leading `@` ignored for the check after trim.

**Deny** treating local pass as availability proof — BotFather remains authoritative for occupied/invalid. Refuse `message` Must not claim available/free/unoccupied.

Code: `username_invalid`.

## Normalize + resume key (Must 2)

- **Username normalize (one fn):** `bfparser.NormalizeUsername` / `newbot.NormalizeUsername` — strip leading `@`, Unicode case-fold.
- **Name:** Exact byte compare (**Deny** implicit lowercase).
- **Sink plan:** canonical — `stdout-json` or `file:` + absolute resolved path (relative resolved at prepare time; parent must exist).
- **Resume key:** JSON `{"name","user","sink"}` with Exact name, normalized user, canonical sink (injective; Deny delimiter games).
- Journal stores **raw args** and **resume key**.

### `--operation-id`

Format: `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` — **Exact** match (**Deny** silent `TrimSpace`).  
Durable registry: `.tgctl/ops/<operation_id>/journal.ndjson` (`newbot.DirStore`); live `ActionCreate` persists idle before dialogue wire.

| Case | Result |
|------|--------|
| Known id + raw args + key match | resume |
| Known id + mismatch | `resume_mismatch` (**Deny** flag override) |
| Previously used id (incl. terminal `failed`/`completed`) | `operation_id_reuse` |
| Unknown id + no unfinished/ambiguous | May create with that id |
| No id + unique unfinished key match | resume |
| No id + zero match + clear store | create_new |
| No id + multiple unfinished key matches | `resume_ambiguous` |
| Any unfinished/ambiguous when creating new | `journal_unfinished` |

## `--dry-run` (Must 4)

Runs without session / `TELEGRAM_API_*`: local validate + deterministic plan transcript.  
**No** MTProto · **No** BotFather messages · **No** sink publish · **No** durable journal/session mutate.

## Local dialogue driver (Must 2–3 harness)

`newbot.Session` advances Closed journal via `bfparser` on **injected** BotFather text, then `DeliverAfterPending` → sink → `completed`.

- Success → durable `pending_result` **with token in journal** → Closed sink → `completed` (delivery-only retry after reopen via `OpenSession`)
- `username_occupied` / `name_invalid` → `failed` (proven no mint)
- unexpected / identity mismatch / token parse fail → `dialogue_unknown`
- **Deny** classify while `pending_result`; **Deny** auto `/newbot` while `dialogue_unknown`

Live path: durable ops journal → `Drive` (Exchange RoundTrip) → Closed sink deliver → `completed`.  
Production Exchange = gotd; Requires Explicit `TGCTL_LIVE_BOTFATHER=1` (see `bot-mint-single-e2e`).  
`TGCTL_BOTFATHER_PEER` May override peer; tests inject `ScriptedExchange` (bypasses live opt-in).
