# tgctl

A CLI for Telegram bot operations and automation, starting with safe, repeatable bot creation.

The first release uses a Telegram user MTProto session to drive [@BotFather](https://t.me/BotFather) through its normal dialogue and deliver the resulting bot token to an explicit secret sink (`file:` or `stdout-json`).

Built for developers and operators who need scriptable bot provisioning without committing credentials, session data, or operational state to the repository.

## Status

Early development. Wave 1 focuses exclusively on bot creation:

- Go CLI foundation with [Cobra](https://github.com/spf13/cobra)
- Telegram user session management
- BotFather dialogue and token extraction
- Explicit secret delivery through supported sinks
- Single-bot creation and catalog-based batch provisioning

Message sending and other bot operations are outside the scope of Wave 1.

## Planned surface (Wave 1)

```text
tgctl session login
tgctl bot create --name … --username … --sink … [--dry-run] [--json]
tgctl catalog run <file> --sink-template …
tgctl version
```

## Design

| Concern | Direction |
|---------|-----------|
| Stack | Go · Cobra · [gotd/td](https://github.com/gotd/td) |
| Bot creation | User MTProto session · BotFather dialogue |
| Authentication | `TELEGRAM_API_ID` / `TELEGRAM_API_HASH` + session file outside git |
| Safety | Dry-run without session · single-writer session lock · fail-closed BotFather parsing |
| Secrets | Explicit sinks: `file:` and `stdout-json` |
| Output | Human-readable by default · machine-readable with `--json` |
| Exit codes | `0` success · `1` operational failure · `2` usage or validation error |

## Repository layout

This repository contains the product code and its public Git history. Product planning and internal ops live outside this repository.

## Future direction

The broader goal is a Telegram infrastructure CLI for developers and automation. Future waves may add Bot API operations such as sending messages and documents through bots managed by a local registry.

These capabilities are not part of Wave 1.

## License

TBD.