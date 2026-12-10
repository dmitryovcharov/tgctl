# Platform-ops lifecycle (install → operate → interrupt → recover → upgrade)

Cross-cut proof that Closed **Trust** (release install/upgrade) · **Understand**
(operator diagnostics) · **Recover** (operational reliability) work **together**
over a binary-version transition — not three isolated greens.

## Shared prefix

1. Install a **prior** published-shaped archive into an isolated root (Explicit
   binary path).
2. Create durable session/journal state and start a mint under that root.
3. Interrupt at a branch-specific point.
4. Upgrade to a **current** archive in the same root (staged install).
5. Resume / re-run on the **Explicit current** archive binary.

## Recovery branches (both Required)

| Branch | Interrupt point | After upgrade |
|--------|-----------------|---------------|
| **A — confirmed mint** | Durable `pending_result` recorded | Delivery-only recovery · second run Does **not** remint |
| **B — unproven mint** | External BotFather side effect **accepted**, client reply lost **before** durable success (`LostReplyExchange`) | Land `dialogue_unknown` / stable `botfather_lost_reply` · **no** remint |

**Deny** Close that greens only A or only B · **Deny** proving B with “send never
accepted” · **Deny** treating separate per-feature fixtures as Equivalent.

## Diagnostics

Refuse/recovery paths expose Exact stable `code` from Closed
[operator-diagnostics.md](./operator-diagnostics.md) (same code human/JSON) —
**Deny** free-form-only failure as Close.

## Isolation

The scenario runs in a temporary isolated directory and uses Explicit unpacked
archive binaries — **Deny** in-tree / `PATH` binary as proof.

## Fake vs live proof bounds (Must 5)

Recorded BotFather doubles (`ScriptedExchange` · `LostReplyExchange`) May prove:

- call sequence and durable journal transitions
- no remint invocation under the modeled **accepted-but-lost-reply** case
- stable refuse codes on recovery after upgrade

They Must **not** be advertised as live BotFather network/protocol verification
under reply loss. Live Telegram behaviour remains out of scope for this fixture.

## Tools

- Go: `go test ./internal/lifecycle/ -count=1`
- Outer: `scripts/verify-platform-ops-lifecycle.sh` (repo root)
