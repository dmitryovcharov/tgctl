# tgctl

CLI for safe, scriptable Telegram bot provisioning and follow-on Bot API sends.

`tgctl` drives [@BotFather](https://t.me/BotFather) through a normal user MTProto session (via [gotd/td](https://github.com/gotd/td)), delivers bot tokens to an **explicit** secret sink (`file:` or `stdout-json`), supports catalog batch mint, and can broadcast via Bot API using tokens bound from a Closed catalog execution.

Credentials, session files, and operation journals stay **outside** git.

## Status

**v0.1.x** is released. Public multi-OS archives (linux / darwin / windows × amd64, plus arm64 where matrixed) ship from GitHub Releases with `SHA256SUMS`.

Live user-session + BotFather mint runs on **unix (macOS/Linux)** and on **Windows** under the NT/Win32 session + `file:` sink contract ([docs/windows-session-security.md](docs/windows-session-security.md)). Windows does **not** inherit unix openat/O_NOFOLLOW/flock guarantees — threat model is Explicit (cross-user / reparse / lock / atomic visibility; **not** same-SID malware or Administrator). Supported GOOS/GOARCH · FS · on-disk format SemVer: [docs/platform-compat-policy.md](docs/platform-compat-policy.md) ([matrix JSON](docs/platform-compat-matrix.json)). Operator-facing refuse codes / remediation / `retryable` semantics: [docs/operator-diagnostics.md](docs/operator-diagnostics.md). Interrupt / crash recovery contract: [docs/operational-reliability.md](docs/operational-reliability.md). Staged Release install / upgrade: [docs/release-artifact-install.md](docs/release-artifact-install.md). Thin cells (Release prior + same-run current): [docs/release-install-thin-cells.md](docs/release-install-thin-cells.md). Cross-cut install→operate→interrupt→recover→upgrade: [docs/platform-ops-lifecycle.md](docs/platform-ops-lifecycle.md).

## Install

Download an archive **and** the same-Release `SHA256SUMS` from [Releases](https://github.com/dmitryovcharov/tgctl/releases). Prefer staged install (digest verify → staging extract → switch):

```bash
python3 scripts/ci/install_release.py install \
  --archive tgctl_0.1.1_darwin_arm64.tar.gz \
  --sums SHA256SUMS \
  --install-root "$HOME/tgctl-install"
"$HOME/tgctl-install/current/tgctl" version
```

Manual extract remains possible for inspection; it is **not** the Close/CI proof path:

```bash
tar -xzf tgctl_0.1.1_darwin_arm64.tar.gz   # pick your asset
chmod +x tgctl                              # unix; Windows → tgctl.exe
./tgctl version
```

From source:

```bash
just build
# or: bash scripts/ci/build-release-binary.sh ./tgctl
./tgctl version
```

## Quick start

```bash
mkdir -p ~/tgctl-run && cd ~/tgctl-run
cp /path/to/tgctl/.env.example .env && chmod 600 .env
# fill TELEGRAM_API_ID / TELEGRAM_API_HASH from https://my.telegram.org/apps
# Prefer absolute TELEGRAM_SESSION_PATH=…/.tgctl/session.json

./tgctl session login --dry-run
./tgctl session login          # interactive phone / code / 2FA

./tgctl bot create --dry-run \
  --name 'My Bot' --username 'my_unique_bot' \
  --sink 'file:./.tgctl/secrets/my_unique_bot.json'

export TGCTL_LIVE_BOTFATHER=1  # Explicit opt-in for live BotFather
./tgctl bot create \
  --name 'My Bot' --username 'my_unique_bot' \
  --sink 'file:./.tgctl/secrets/my_unique_bot.json'
```

Full operator guide (catalog, broadcast, sinks, safety): **[docs/howto-live.md](docs/howto-live.md)**.

## Commands

| Command | Role |
|---------|------|
| `tgctl version` | SemVer + commit (no Telegram) |
| `tgctl session login` | Durable user MTProto session |
| `tgctl bot create` | Single BotFather mint → sink |
| `tgctl catalog run` | Batch mint from JSON catalog |
| `tgctl broadcast send` | Bot API send; token bound from Closed catalog execution |
| `tgctl managed create` | Optional official managed-bots path (Distinct from BotFather) |

Common flags: `--dry-run` · `--json`. Live BotFather mint also needs `TGCTL_LIVE_BOTFATHER=1`.

## Design

| Concern | Direction |
|---------|-----------|
| Stack | Go · [Cobra](https://github.com/spf13/cobra) · [gotd/td](https://github.com/gotd/td) |
| Auth | `TELEGRAM_API_ID` / `TELEGRAM_API_HASH` + session file (see [`.env.example`](.env.example)) |
| Secrets | Explicit sinks only — tokens not in CLI `message` / logs |
| Safety | Dry-run without session · single-writer session lock (unix `flock` · Windows exclusive handle — see [windows-session-security.md](docs/windows-session-security.md)) · fail-closed path/BotFather parsing |
| Output | Human default · `--json` envelopes |
| Exit codes | `0` success · `1` failed · `2` refused · `3` Telegram/network |

## Local verify

```bash
just verify    # gofmt · vet · test · shared CGO_ENABLED=0 build · Exact version surface
```

CI: least-privilege workflows, SHA-pinned Actions, tagged Release → deterministic `tgctl_<VERSION>_<os>_<arch>.tar.gz` + `SHA256SUMS`. See `docs/github-actions-ci-harden.md`.

## License

TBD.
