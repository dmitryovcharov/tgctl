# How-to: run tgctl live (BotFather mint → sink → catalog → broadcast)

Practical operator guide for the `tgctl` binary.  
Releases: [github.com/dmitryovcharov/tgctl/releases](https://github.com/dmitryovcharov/tgctl/releases).

Do **not** commit credentials, session files, operation journals, or token sinks.

---

## What you need

| Item | Where from | Used by |
|------|------------|---------|
| `tgctl` binary | [Releases](https://github.com/dmitryovcharov/tgctl/releases) or `just build` | everything |
| `TELEGRAM_API_ID` / `TELEGRAM_API_HASH` | [my.telegram.org/apps](https://my.telegram.org/apps) | `session login`, live mint |
| Phone + login code (+ 2FA if enabled) | Telegram app | `session login` interactive prompts |
| Interactive TTY | real terminal (not a pipe) | `session login` |
| `TGCTL_LIVE_BOTFATHER=1` | Explicit env opt-in | live `bot create` / `catalog run` |
| Writable dir for session + ops + sinks | outside git | durable state |

**Platform:** live user-session + BotFather mint runs on **unix (macOS/Linux)** and **Windows**.  
Windows uses a Distinct NT/Win32 contract (handle-relative path walk · exclusive lock handle · `file:` temp+flush+no-replace rename) — see [windows-session-security.md](./windows-session-security.md). Do **not** assume unix openat/flock semantics on Windows; ACL “user-only” is cross-user isolation only (not same-SID). Supported arches / filesystems / format SemVer (read+write): [platform-compat-policy.md](./platform-compat-policy.md). Stable refuse `code` · remediation · `retryable` (state-dependent): [operator-diagnostics.md](./operator-diagnostics.md). Interrupt / crash recovery: [operational-reliability.md](./operational-reliability.md). Staged Release install / upgrade (integrity≠authenticity): [release-artifact-install.md](./release-artifact-install.md). Thin cells transport: [release-install-thin-cells.md](./release-install-thin-cells.md). Cross-cut lifecycle (install→interrupt→upgrade→resume): [platform-ops-lifecycle.md](./platform-ops-lifecycle.md).

**Exit codes:** `0` success · `1` operational/invariant failed · `2` refuse (validation / busy / missing opt-in) · `3` Telegram/network where applicable.

---

## 1. Get the binary

### From GitHub Release (example `v0.1.1`)

```bash
# pick your OS/arch asset from:
# https://github.com/dmitryovcharov/tgctl/releases

curl -fsSL -o tgctl.tgz \
  https://github.com/dmitryovcharov/tgctl/releases/download/v0.1.1/tgctl_0.1.1_darwin_arm64.tar.gz
tar -xzf tgctl.tgz
chmod +x tgctl
./tgctl version
# expect: tgctl 0.1.1 (<commit>)
```

### From source

```bash
just build
# or: bash scripts/ci/build-release-binary.sh ./tgctl
./tgctl version
```

---

## 2. Working directory and `.env`

CWD matters: dotenv is **Exact** `./.env` in the process CWD only  
(no parent walk, no `$HOME`, no alternate names).

```bash
mkdir -p ~/tgctl-run && cd ~/tgctl-run
cp /path/to/tgctl/.env.example .env
chmod 600 .env
```

Fill `.env`:

```bash
# Required for session + live mint
TELEGRAM_API_ID=12345678
TELEGRAM_API_HASH=0123456789abcdef0123456789abcdef

# Prefer absolute path; dir 0700 / file 0600 once written
TELEGRAM_SESSION_PATH=/Users/YOU/tgctl-run/.tgctl/session.json
```

Rules:

- Explicitly **exported** env vars always win over `.env`.
- Present-but-empty in the process env is **not** filled from `.env`.
- Optional proxy (gotd dial): `ALL_PROXY` / `HTTPS_PROXY` / `HTTP_PROXY`  
  (example: `ALL_PROXY=socks5h://127.0.0.1:1337`).

Default session path if unset: `./.tgctl/session.json` (relative to CWD).

Durable ops journals default under: `./.tgctl/ops/`.

**Never commit** `.env`, `.tgctl/`, or token sink files.

See also [`.env.example`](../.env.example).

---

## 3. Session login (once per machine/user)

```bash
cd ~/tgctl-run
export TELEGRAM_API_ID=…          # or rely on .env
export TELEGRAM_API_HASH=…
# TELEGRAM_SESSION_PATH=…         # optional if set in .env

./tgctl session login --dry-run   # policy only; no file create
./tgctl session login             # interactive
```

Prompts (stderr; values are not written into JSON envelopes / logs):

1. `phone number (international):` → e.g. `+79001234567`
2. `login code:` → code from Telegram
3. If 2FA enabled: `2FA password:` (no echo)

Success → session file at `TELEGRAM_SESSION_PATH`.  
Busy lock → `session_busy` (another process holds the session lock — unix `flock` or Windows exclusive handle; wait or exit the other process).  
`--force-unlock` only journals intent; it cannot steal a live lock.

---

## 4. Live BotFather gate

Live MTProto BotFather traffic requires Explicit opt-in:

```bash
export TGCTL_LIVE_BOTFATHER=1
```

Accepted values: `1` / `true` / `yes` (case-insensitive).  
Unset → refuse `live_botfather_required` (CI-safe default).

Dry-run paths do **not** need this flag and do **not** need a session.

---

## 5. Create one bot

### Dry-run (no network / no session mutate)

```bash
./tgctl bot create --dry-run \
  --name 'My Bot' \
  --username 'my_unique_bot' \
  --sink 'file:./.tgctl/secrets/my_unique_bot.json'
```

### Live

```bash
export TGCTL_LIVE_BOTFATHER=1
mkdir -p .tgctl/secrets && chmod 700 .tgctl .tgctl/secrets

./tgctl bot create \
  --name 'My Bot' \
  --username 'my_unique_bot' \
  --sink 'file:./.tgctl/secrets/my_unique_bot.json'
```

Flags:

| Flag | Meaning |
|------|---------|
| `--name` | BotFather display name |
| `--username` | Bot username (`…_bot`); local rules + uniqueness vs Telegram |
| `--sink` | `file:<path>` **or** `stdout-json` |
| `--operation-id` | resume Exact prior operation |
| `--json` | machine envelope on stdout |
| `--dry-run` | plan only |

**Where the bot token goes**

- `file:…` → JSON result file (0600); parent path safety / no symlinks  
- `stdout-json` → one JSON envelope on stdout (token field present there; **not** in `message` / logs)

Operation journal: `.tgctl/ops/<operation_id>/`.

Typical flow: BotFather success → durable `pending_result` → sink publish → `completed`.  
If sink failed after mint: retry delivery (same op) — do **not** remint.

---

## 6. Catalog (batch mint)

Catalog file is **JSON** (unknown keys → refuse). Minimal shape:

```json
{
  "bots": [
    { "name": "Alpha", "username": "alpha_xxxx_bot" },
    { "name": "Beta",  "username": "beta_xxxx_bot" }
  ]
}
```

**Sink xor (strict):**

- either `--sink-template` applied to **all** rows, **or**
- **every** row has its own `"sink"`  
- mixing template + partial per-row → refuse

Template placeholders (Exact): `{u}` = normalized username · `{n}` = path-safe name.

```bash
# Dry-run — full preflight + plan, zero MTProto
./tgctl catalog run ./bots.json --dry-run \
  --sink-template 'file:./.tgctl/secrets/{u}.json'

# Live
export TGCTL_LIVE_BOTFATHER=1
./tgctl catalog run ./bots.json \
  --sink-template 'file:./.tgctl/secrets/{u}.json'
```

Save the printed **`catalog_execution_id`** — required later for broadcast token bind.

Resume / unfinished:

- same catalog fingerprint + sink plan → continue  
- mismatch → refuse  
- `--new-execution` → Explicit new id only (does not auto-remint previously created bots)

Per-row `"sink": "stdout-json"` under catalog uses an **aggregate** stdout publish (one envelope), not N per-row prints.

---

## 7. Broadcast (Bot API)

Distinct from BotFather mint. Token is bound from a **Closed** catalog execution — not typed as the primary path.

```bash
# Dry-run
./tgctl broadcast send --dry-run \
  --catalog-execution-id 'YOUR_CATALOG_EXECUTION_ID' \
  --bot 'alpha_xxxx_bot' \
  --dest '@some_chat' \
  --dest '-1001234567890' \
  --text 'hello from tgctl'

# Live (needs network Bot API; no TGCTL_LIVE_BOTFATHER)
./tgctl broadcast send \
  --catalog-execution-id 'YOUR_CATALOG_EXECUTION_ID' \
  --bot 'alpha_xxxx_bot' \
  --dest '@some_chat' \
  --text 'hello from tgctl'
```

| Flag | Meaning |
|------|---------|
| `--catalog-execution-id` | Closed mint execution (token bind SSOT) |
| `--bot` | catalog bot username whose token to use |
| `--dest` | repeatable chat id or `@username` |
| `--text` | message body |
| `--token` | optional; if set Must Exact-match catalog-bound token |
| `--dry-run` | validate + plan only |

Missing/invalid bind or dest → refuse exit `2` (no partial fan-out as success).

---

## 8. Managed bots (optional path)

Official `bots.createBot` style path — **Distinct** from `bot create` / BotFather.

```bash
./tgctl managed create --dry-run --name 'M' --username 'm_xxxx_bot'
```

Live requires a capable manager session and rights probe (`can_manage_bots`).  
Not the default mint path; prefer BotFather (`bot create` / `catalog run`) unless you Explicitly need managed APIs.

---

## 9. Quick verification matrix

| Goal | Command |
|------|---------|
| Binary / SemVer | `./tgctl version` · `./tgctl version --json` |
| Creds/path policy | `./tgctl session login --dry-run` |
| Single mint plan | `./tgctl bot create --dry-run --name … --username … --sink …` |
| Catalog plan | `./tgctl catalog run bots.json --dry-run --sink-template '…'` |
| Broadcast plan | `./tgctl broadcast send --dry-run --catalog-execution-id … --bot … --dest … --text …` |
| Local product gate | `just verify` |

---

## 10. Safety checklist

- [ ] Secrets and `.tgctl/` outside git; `.env` mode `600`
- [ ] Session path has no `..` / symlink / hardlink (fail-closed)
- [ ] Live mint only with `TGCTL_LIVE_BOTFATHER=1` and a real TTY login
- [ ] Token only via sink / catalog bind — not pasted into chat logs
- [ ] One writer on the session file
- [ ] Host OS matches documented session contract (unix openat **or** Windows NT/Win32 SSOT)
- [ ] After mint sink failure: retry delivery, do not remint the same username

---

## Related

- [`.env.example`](../.env.example)
- [README](../README.md)
- CI / Release contract: [`github-actions-ci-harden.md`](./github-actions-ci-harden.md)
- Releases: https://github.com/dmitryovcharov/tgctl/releases
