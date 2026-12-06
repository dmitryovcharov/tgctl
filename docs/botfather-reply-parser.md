# BotFather reply parser (v1)

Fail-closed classification of @BotFather text before live dialogue depends on it.

## Supported locales (Exact)

| Locale | Code |
|--------|------|
| English | `en` |

Unsupported locale → Exact class `botfather_unexpected` (**Deny** silent fallback to `en`).

## Classification set (Exact)

Dialogue steps: `ask_name` · `ask_username` · `success`  
Terminal errors: `username_occupied` · `name_invalid` · `token_parse_failed` · `bot_identity_mismatch`  
Catch-all: `botfather_unexpected`

Unknown / unmatched text → `botfather_unexpected` (**Deny** open class set / guessing).

## English phrase anchors (fixture-proven)

| Class | Required substring (case-sensitive) |
|-------|-------------------------------------|
| `ask_name` | `Alright, a new bot. How are we going to call it?` |
| `ask_username` | `Good. Now let's choose a username for your bot.` |
| `username_occupied` | `Sorry, this username is already taken.` |
| `name_invalid` | `Sorry, that name is invalid.` |
| `success` | `Done! Congratulations on your new bot.` **and** `Use this token to access the HTTP API:` |

Corpus files: `internal/bfparser/testdata/botfather/en/*.txt`.

## Success extract rules

1. Classify as `success` Only when **both** success anchors match (positively identified).
2. Token window = text after `Use this token to access the HTTP API:` up to (exclusive) `Keep your token secure` when present, else remainder of message.
3. Count Bot API token shapes `\d{5,}:[A-Za-z0-9_-]{20,}` **inside that window only** — Exactly one → extract; zero or two+ → `token_parse_failed`.
4. Observed username = first `t.me/<user>` capture in the success text; compare to requested via documented normalize (strip leading `@`, Unicode case-fold). Mismatch → `bot_identity_mismatch` (**Distinct** from `token_parse_failed`).
5. **Deny** scavenging token-shaped substrings from non-success messages as a fallback path.

## Logging

Parser exported summaries / errors Must **not** include raw BotFather bodies or extracted tokens (may contain secrets). Use `Result.SafeSummary()` only.
