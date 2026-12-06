# Bot mint catalog (v1)

Declarative multi-bot mint from one JSON catalog. Live path acquires one
session lock and mints rows sequentially in catalog order (durable tip under
`.tgctl/catalog/`). `--dry-run` always runs preflight + deterministic plan
without session/creds.

## Schema

```json
{
  "bots": [
    {"name": "Demo", "username": "DemoCatalogBot", "sink": "stdout-json"}
  ]
}
```

- Required top key: `bots` (non-empty array). Unknown top/row keys → Exact `catalog_unknown_key`.
- Row keys Exact ∈ `{name, username, sink}`. `sink` optional when `--sink-template` covers all rows.
- v1 parse surface: **JSON only** (YAML May land later without silent format guess).

## Sink xor

Either:

1. `--sink-template <spec>` applied to **all** rows (no per-row `sink`), or
2. **every** row declares its own `sink`.

Mixing template + any per-row `sink` → Exact `sink_xor_violation`. Missing both → `missing_sink`.

## `--sink-template` placeholders (Exact)

| token | value |
|-------|--------|
| `{u}` | normalized username (`NormalizeUsername`) |
| `{n}` | path-safe `name` (Deny `/` · `\` · `..` · controls) |

Undocumented tokens (e.g. `{username}`) → Exact `sink_template_invalid`.
After substitution, every `file:` path passes the same path preflight as ordinary
sinks (existing parent, no worktree, no `..`). Two rows → same normalized
`file:` → Exact `sink_duplicate_file` before mint.

## Preflight + fingerprint

Before any BotFather message: validate all usernames (local rules), normalized
username duplicates, names, sink plans, then compute fingerprint =

SHA-256 of deterministic JSON `{schema_version, rows:[{name,username,sink},…]}`
in **catalog row order**. Timestamps and the absolute catalog file path are
**excluded**. Durable tip under `.tgctl/catalog/<id>/tip.json` pins
`catalog_execution_id` + fingerprint + ordered normalized `sink_plan`.
Unfinished tip + fingerprint mismatch → `catalog_fingerprint_mismatch`.
Unfinished tip + sink-plan mismatch → `catalog_sink_plan_mismatch`.
Corrupt / missing / incomplete tip.json → `catalog_tip_unreadable`
(**Deny** treating unproven mint outcome as safe to rerun).
Status Exact ∈ `{unfinished,dialogue_unknown,completed,failed}` — unknown →
`catalog_tip_unreadable` (Deny silent terminal bypass).
`row_status=created` without durable `row_ops` operation_id →
`catalog_tip_unreadable`. Durable `row_status=skipped` is Denied —
`skipped` is runtime-only when the row is already `created` in the **same**
`catalog_execution_id`. Two unfinished tips → `catalog_resume_ambiguous`.
New executions persist `prior_execution_ids` + `row_records`
(`exclude` for prior created/skipped; `include` for prior failed) and
ordered `usernames`. A new catalog that still includes a prior successful
mint username → `catalog_remint_denied` (Must Explicitly exclude those rows).
Unfinished tip with empty fingerprint → `catalog_tip_unreadable`.
`--new-execution` is the Explicit only path to a new `catalog_execution_id`
after any prior durable tip (terminal completed/failed included) —
omit → `catalog_new_execution_required`. While unfinished/`dialogue_unknown`
→ `catalog_unfinished` (Deny `--new-execution` bypass).

## Mint vs delivery

BotFather success → per-row `pending_result` (mint done). Delivery/`completed`
is Distinct (file publish or catalog aggregate stdout). Collector accumulates
stdout-json rows; **Deny** printing N envelopes from the sink itself.

## Catalog stdout publication (Must 3)

When any row sink is `stdout-json`, the catalog emits **one** aggregate envelope
(`catalog_execution_id` + per-row `operation_id`/results; tokens only for those
rows) reconstructible from the durable tip draft **before** publish.

Phases (Exact on tip `publication`):

1. `publication_pending` — durable aggregate draft staged
2. `publication_attempted` — write begun
3. `publication_done` — Exact full write success, then `MarkCompleted`

Publish success **only** when `n == len(payload)` **and** `err == nil`
(Exact `catalog_publish_failed` on short write · partial JSON · EPIPE · failed
newline · or full-n with non-nil err). Incomplete/error → tip stays unfinished
(**Deny** complete-before-publish). May republish from durable draft
(at-least-once; consumer dedupes by `catalog_execution_id`) — **Deny** remint
from stdout failure.

## Dry-run

`tgctl catalog run <file> --dry-run` → full preflight + plan transcript;
no MTProto · no session lock · no durable catalog mutate · no sink publish.
Catalog **file is required** even for dry-run — **Deny** success stub when
preflight never ran (`catalog run --dry-run` with no file → Exact `invalid_args`).

## Live

`tgctl catalog run <file>` (no `--dry-run`) → full preflight, then durable
`catalog_execution_id` tip + sequential per-row BotFather mint under one
session lock. Requires session creds; real gotd Requires Explicit
`TGCTL_LIVE_BOTFATHER=1` (test harness inject bypasses). Rows already
`created` in the same execution → Exact `skipped`. Catalog stdout-json rows
emit one aggregate envelope after durable publication phases (see above);
file-only catalogs may complete without aggregate stdout.
