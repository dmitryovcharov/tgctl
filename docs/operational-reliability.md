# Operational reliability (interrupt · crash · recovery)

Mint / session / sink flows survive **process interrupt** and safe re-run without
corrupting durable state. Reliability comes from the **durable state machine**,
not a generic retry loop.

**Close scope (`size:m`):** one OS cell (unix Proven first) · controlled fake
BotFather · existing journal/`pending_result` machine — **Deny** advertising full
Unix+Windows signal/lock/matrix parity without bumping size or splitting.

**Related:** [telegram-dialogue-state.md](./telegram-dialogue-state.md) ·
[operator-diagnostics.md](./operator-diagnostics.md) ·
[bot-token-secret-sink.md](./bot-token-secret-sink.md) ·
[exit-codes.md](./exit-codes.md).

## Graceful cancel vs process crash

| Class | Mechanism | Recovery |
|-------|-----------|----------|
| Graceful cancel | Unix: **SIGINT** and **SIGTERM** each supported and Proven **separately**; Windows: console cancel → `os.Interrupt` (Equivalent) when Proven — **Deny** claiming SIGTERM parity on Windows from unix proofs | In-process context cancel; durable tip unchanged except Explicit MarkUnproven when send may have started |
| Abrupt process death | Unix **SIGKILL** / Windows `TerminateProcess` | **Recovery-only** — **Deny** claiming an in-process cancel handler ran |
| Power loss / torn FS metadata / OS crash storage | **Unproven** in this feature | **Deny** advertising power-loss durability from process-kill proofs alone |

## Fault-injection matrix (critical transitions)

| Point | Expected |
|-------|----------|
| Before BotFather send | No mint · re-run safe under journal rules |
| During send (external **accepted**, client lost reply) | `dialogue_unknown` · **Deny** remint |
| After BotFather success, before durable `pending_result` | Recovery Must **not** assume mint absence → unknown/refuse, not silent remint |
| After `pending_result` | Delivery/recovery only · cancel Must not remint |
| During sink temp write | No partially published dest |
| After successful rename/publish | Recovery recognizes dest **and** content identity (digest) |
| After durable `completed` | Re-run does not remint |

Idempotent recovery (Must 8) is Proven **on each applicable matrix point**, not by a
separate happy-path-only test.

## Fake BotFather bounds

A recorded/scripted Exchange May prove call sequence · durable transitions · no
remint under **accepted-but-lost-reply**. Fake Must **not** be claimed as live
BotFather / network-protocol proof under reply loss.

## Cancel while awaiting lock

Unix session lock May block waiting for the holder. Cancellation during that wait
Must: release no false lock · not proceed to the guarded operation after cancel ·
Exact refuse (`session_lock_canceled`). Prefer `WithSessionLockWait` so the guarded
operation is the callback (cancel before start ⇒ callback not invoked). 
`AcquireSessionLockWait` covers wait/cancel without binding post-acquire release.
Non-blocking busy (`session_busy`) remains the fast path when wait is not requested.

## Exit map honesty

Interrupted / refused / ambiguous paths use Exact exit codes from
[exit-codes.md](./exit-codes.md) — **Deny** exit 0 on unproven completion.
`dialogue_unknown` and cancel refuses are exit **2**.

## Forward diagnostics registration

New public refuse classes introduced here (`session_lock_canceled`,
`operation_canceled`) are registered in `internal/opdiag` per Closed
`operator-diagnostics` forward rule.

## Non-goals

Distributed multi-host failover · changing BotFather dialogue semantics · metrics ·
generic retry framework · absolute power-loss durability · claiming live BotFather
network-loss behavior from a fake.
