# gotd durable inbox spike — pin `github.com/gotd/td@v0.176.0`

Lab notes for `feature:gotd-durable-inbox-spike`. Exact pin Must match `go.mod`.

## Pin

| Field | Value |
|-------|-------|
| Module | `github.com/gotd/td` |
| Version | **`v0.176.0`** |
| Surface | `telegram/updates` Manager + `StateStorage` + `Config.StopOnApplyError` |

## Experimental proof (on this pin)

Locked by `PinSession` / `HandlerErrorProbe` (real `updates.Manager` + `FileStorage` on **`github.com/gotd/td@v0.176.0`**, offline stub API — no live Telegram).  
`go test ./internal/gotdinbox -run 'TestGotdManager_|TestFileInbox_'`.  
**Deny** citing `ApplyGate`/`ApplyOne` as pin-level experimental proof — those are inbox pipeline helpers only.

| Question | Finding on v0.176.0 |
|----------|---------------------|
| When is update state/cursor persisted relative to Handler return? | Checkpoint (`StateStorage` pts/qts/seq) is written **after** a successful Handler call on the apply path. With **`StopOnApplyError=true`**, a failed Handler is **not** followed by that checkpoint write. **Proven:** `TestGotdManager_HandlerThenCursor_StopOnApplyError` (order handler→inbox_append→cursor pts=11). |
| Handler error behavior | Default (`StopOnApplyError=false`): log and continue (cursor may advance past a failed local effect). **`StopOnApplyError=true`**: Run stops; checkpoint for that apply path is not advanced; handlers Must be idempotent because updates after the last successful checkpoint are delivered again. **Proven:** `TestGotdManager_HandlerError_DoesNotAdvanceCursor` (pts stays 10). |
| Crash between receive and durable result persist | If Handler has not returned nil, checkpoint is not advanced → update is eligible for redelivery after restart (`Forget=false`). Product Must durable-append **inside** Handler before returning nil. Inbox Must be process-durable (`FileInbox` / later product store) — **Deny** MemInbox as the sole production inbox. **Proven:** `TestFileInbox_SurvivesProcessRestart`. |
| Duplicate delivery after restart | Expected after incomplete apply; **Deny** non-idempotent handlers. Inbox key = Exact update identity; Append is idempotent on same key+payload. |
| `UpdateShortSentMessage` | Manager converts via `convertShortSentMessage` then `handleUpdates` (**one** Handler delivery). **Deny** also applying the same RPC UpdatesClass through `updates/hook.UpdateHook` into a second durable-append path (double-apply). **Proven:** `TestGotdManager_ShortSentConvertedOnce_NoHookDup`. |
| Can durable inbox precede cursor without a second consumer of the same updates? | **Yes**, on this pin: Handler = durable Append only; cursor = gotd Storage after Handler success; a **separate** inbox consumer performs idempotent process → op-journal → inbox done. One Manager Handler stream — no second live updates consumer. |

## Land gate (Must 3)

**Decision: (a) achievable and fixture-locked.**

Order:

1. receive (Manager apply path)
2. durable inbox **Append** (Handler)
3. cursor advance (`StateStorage`, only after Handler nil + `StopOnApplyError=true`)
4. idempotent process (inbox consumer)
5. op-journal (later feature)
6. inbox done

**Deny** treating `updates.getDifference` / `getChannelDifference` alone as healing a lost local apply — gotd docs state those RPCs do not return full event sequences; we rely on durable inbox + idempotent redelivery, not getDifference-as-repair.

**Deny** shipping product updates handling with `StopOnApplyError=false`.

## Non-goals (this spike)

Product BotFather state machine · sink bytes · session lock · live Telegram required in default CI.
