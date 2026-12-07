# Managed bots MTProto path

Explicit create via official managed-bots MTProto (`bots.checkUsername` /
`bots.createBot` family) — **Distinct** from BotFather dialogue / `bot create`
(Must 1).

## Commands

```
tgctl managed create --name <n> --username <u> [--dry-run] [--json]
```

- Root command: `managed` (Deny folding under `bot` / BotFather SSOT).
- Child: `create`.

## Manager gate (Must 2)

`can_manage_bots` Must be proven by a **RightsSource** probe of the actual
manager (session / MTProto). **Deny** treating `--can-manage-bots` (or any
caller string) as proof — that flag Exact-refuses `manager_capability_self_assert`.

| source result | outcome |
|---------------|---------|
| Allowed | preflight continues |
| Denied / Unknown / nil source | Exact `manager_cannot_manage_bots` |

Production MTProto rights probe is a later slice; until then nil source fails
closed. Tests inject `StaticRights`.

## Dry-run (Must 3)

`--dry-run` → name/username + probed capability + deterministic plan
(`managed_dry_run_plan`). **Deny** MTProto create/mutate.

## Live

Validates then Exact refuses `managed_bots_not_implemented` (Deny silent fake
create). Live `bots.createBot` wire is a later slice.

## Non-goals

Replacing BotFather path in v1 · Browser UI automation.
