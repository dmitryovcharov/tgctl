# gotd user session — `feature:gotd-user-session`

## Creds SSOT

- Process environment is SSOT for `TELEGRAM_API_ID` / `TELEGRAM_API_HASH` / `TELEGRAM_SESSION_PATH`.
- Optional Exact dotenv: **`./.env` in process CWD only** (`config.ExactDotEnvBase`).
  - Deny parent walk / `$HOME` / alternate basenames.
  - Fills **only unset** keys (`os.LookupEnv`); Explicit exported env — including empty — wins (Deny dotenv override of present-empty).
- `usersession.Login` Requires API id+hash before dry-run inspect, session reuse, or dial (Deny reuse-with-missing-creds).
- Login session Store/Ensure uses **BoundStorage** (held dirfd + `openat`/`O_NOFOLLOW` **per path component** from `/`) — Deny pathname `session.FileStorage` and Deny binding through ancestor symlinks (e.g. macOS `/var` → prefer paths under `$HOME` / project CWD without symlink components).

- Missing id/hash on `tgctl session login` → refuse exit **2** (baseline codes).

## Path safety

- Session parent dir **0700**; session file **0600**.
- `Lstat` + `openat(..., O_NOFOLLOW)` — Deny symlink session file or path components.
- Hard link (`nlink>1`) → `session_path_hardlink`.
- Non-empty corrupt/ambiguous session → `session_corrupt` (**Deny** silent overwrite as re-login).
- Valid stored auth key → `session_reused` (no re-prompt).

## Interactive / dry-run

- No TTY when login would prompt → `session_login_notty` exit **2**.
- Live MTProto dial honors process proxy env (`ALL_PROXY` / `HTTPS_PROXY` /
  `HTTP_PROXY`) via `golang.org/x/net/proxy` — **no** hardcoded SOCKS host.
- Deny hanging on ordinary stdin; Deny logging login code / 2FA / session material into envelopes.
- `tgctl session login --dry-run` validates policy **without** creating/modifying the session file (or its parent dir).

## Session concurrency lock (`feature:session-concurrency-lock`)

- Non-dry-run `session login` acquires POSIX **`flock`** (`LOCK_EX|LOCK_NB`) on
  `<session-basename>.lock` under the verified session dir **before** reuse/MTProto.
- Held → Exact `session_busy` exit **2**. Deny PID-file-only as sole safety.
- Lock releases on fd close / process exit (OS Prefer).
- `--force-unlock` journals Explicit operator intent on stderr; **cannot** steal a
  live flock. May: Windows `LockFileEx` note (not implemented in this slice).

## Live auth

`usersession.Login` runs `telegram.Client` + `auth.NewFlow` on Exact gotd pin when interactive and session absent. Auth RPC failures map to Exact codes (`auth_phone_code_invalid` · `auth_password_invalid` · `auth_failed`) — Deny silent retry.
