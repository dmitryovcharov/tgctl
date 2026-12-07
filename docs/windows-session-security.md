# Windows session + file-sink security contract

SSOT for `feature:windows-session-native`. Distinct from unix openat/O_NOFOLLOW/flock.
Platform arches / FS matrix / format SemVer: [platform-compat-policy.md](./platform-compat-policy.md).

## Threat model (Must 1)

**We claim protection against:**

- other unprivileged local users (ACL user-only on session/sink paths)
- accidental file/directory substitution
- concurrent processes contending for the same session lock
- reparse-point / symlink / junction attacks on session and `file:` sink paths

**We Explicitly do not claim protection against:**

- local Administrator
- a malicious process running under the **same user SID**

ACL “user-only” is **cross-user isolation only**. It does **not** isolate same-SID
processes. Cross-user ACL checks apply at the **session/sink leaf boundary** (the
directory that receives the lock/file), **not** on shared OS ancestors such as
`C:\Users` or the volume root — **Deny** rejecting safe per-user destinations
because a shared ancestor DACL grants other unprivileged SIDs.

## Path / reparse / TOCTOU (Must 2)

Every path component is **reparse**-validated on a held handle while the parent
remains open (component-swap TOCTOU). `refuseNonUserACL` + user-only tighten run
at the **leaf** session/sink directory only (cross-user isolation). ACL refusal
at that boundary covers Everyone / Authenticated Users / `BUILTIN\Users` /
foreign user SIDs / CREATOR OWNER (inheritable CREATOR OWNER is a foreign-user
grant channel — **Deny** allowlisting that SID). Owner SID is checked too: a
foreign unprivileged owner retains implicit `WRITE_DAC` and can rewrite the DACL
— **Deny** DACL-only acceptance of such objects. Pathname pre-checks alone are
not trusted; `..` components are refused on the supplied path before any lexical
Clean so `junction\..` cannot be erased before the walk. Drive-relative shapes (`C:foo` and bare `C:`) are Exact refused — **Deny**
treating them as rooted `C:\…` walks or cwd-join.
Component walks split on the single Windows separator (`filepath.Separator`) —
**Deny** splitting on `\\` (would skip per-component validation). After a
component is reparse-validated, subsequent security-sensitive ops Prefer retained
handles (directory-scoped create/open) — **Deny** `os.Stat`/`Lstat` then pathname
`CreateFile` as the sole gate. Reparse/junction/symlink components → Exact refuse
(`session_path_reparse` / related). Unsupported filesystem → Exact unsupported.

API selection (Win32 vs NT) alone is not proof of safety.

## Session lock (Must 3)

Mutual exclusion via a live open handle (exclusive share mode / `LockFileEx` as
implementation detail). Loser → Exact `session_busy`. Lock-file existence alone is
**not** the mutex. Owner process exit releases the lock; a later process may acquire.

Session replace (existing dest): disposition-delete on the held dest handle Must
succeed and absence Must be proven before no-replace publish. Any step failure →
**Deny** success (including ignored `NtSetInformationFile` disposition errors).

## `file:` sink (Must 3)

**Atomic visibility** and **crash durability** are separate:

| Tier | Guarantee |
|------|-----------|
| Process crash | No partially published destination |
| OS crash | Only the documented NTFS-backed recovery for the publish primitive |
| Power loss | Only if Explicitly Proven for the supported FS/config — **Deny** claiming power loss durability solely from `FlushFileBuffers` + rename |

Publish sequence: temp in **same** directory as dest → full write → content flush →
atomic rename **without** replacing existing dest → existing dest → Exact
`sink_dest_exists` and dest unchanged. Any step failure → **Deny** success.

## Adversarial tests (Must 4)

PR/tag verify runs Windows-built package tests on `windows-latest` (not
cross-compile-only / not version-smoke-only as Close for this feature).
Unsupported-FS cases May use a test double when a non-NTFS volume cannot be
mounted on the hosted runner.
