package usersession

import (
	"context"
	"sync"
	"time"
)

// acquireSessionLockFn is AcquireSessionLock by default; tests may swap to
// force cancel-vs-acquire races (Must 6).
var acquireSessionLockFn = AcquireSessionLock

// waitBeforeFnHookForTest runs after the lock is held and cancel-safe start
// is armed, before fn (tests only).
var waitBeforeFnHookForTest func()

// SetAcquireSessionLockForTest swaps the lock acquire used by Wait (tests only).
// Pass nil to restore the production AcquireSessionLock.
func SetAcquireSessionLockForTest(fn func(Resolved) (*SessionLock, error)) {
	if fn == nil {
		acquireSessionLockFn = AcquireSessionLock
		return
	}
	acquireSessionLockFn = fn
}

// SetWaitBeforeFnHookForTest injects a hook at the WithSessionLockWait
// lock-held → fn boundary. Pass nil to clear.
func SetWaitBeforeFnHookForTest(fn func()) {
	waitBeforeFnHookForTest = fn
}

// AcquireSessionLockWait polls until the lock is held or ctx is canceled.
// On cancel during the wait: Exact session_lock_canceled and no lock remains
// held. The wait ctx does not bind post-acquire release — Prefer
// WithSessionLockWait when the guarded operation Must not start after cancel
// (Must 6 linearization).
func AcquireSessionLockWait(ctx context.Context, r Resolved) (*SessionLock, error) {
	return pollSessionLockWait(ctx, r)
}

// WithSessionLockWait waits for the session lock then runs fn while holding it.
// The lock is always released before return.
//
// If ctx is canceled before fn starts, fn is not called and the refuse is
// Exact session_lock_canceled — Deny proceeding with the guarded operation
// after cancel (Must 6). This is the cancel-safe linearization point: the
// guarded op is fn, not a returned lock that can race AfterFunc/return.
func WithSessionLockWait(ctx context.Context, r Resolved, fn func(*SessionLock) error) error {
	if fn == nil {
		return pathRefuse(RefuseLockCanceled, "session lock wait canceled")
	}
	l, err := pollSessionLockWait(ctx, r)
	if err != nil {
		return err
	}
	return runWithWaitLock(ctx, l, fn)
}

func pollSessionLockWait(ctx context.Context, r Resolved) (*SessionLock, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, pathRefuse(RefuseLockCanceled, "session lock wait canceled")
		}
		l, err := acquireSessionLockFn(r)
		if err == nil {
			if ctx.Err() != nil {
				_ = l.Release()
				return nil, pathRefuse(RefuseLockCanceled, "session lock wait canceled")
			}
			return l, nil
		}
		if CodeOf(err) != RefuseBusy {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, pathRefuse(RefuseLockCanceled, "session lock wait canceled")
		case <-time.After(15 * time.Millisecond):
		}
	}
}

func runWithWaitLock(ctx context.Context, l *SessionLock, fn func(*SessionLock) error) (err error) {
	defer func() { _ = l.Release() }()

	var gate sync.Mutex
	started := false

	// Cancel before start → do not call fn (and Release via defer / Once).
	stop := context.AfterFunc(ctx, func() {
		gate.Lock()
		defer gate.Unlock()
		if !started {
			l.releaseFromContext()
		}
	})

	gate.Lock()
	if ctx.Err() != nil {
		gate.Unlock()
		stop()
		return pathRefuse(RefuseLockCanceled, "session lock wait canceled")
	}
	if hook := waitBeforeFnHookForTest; hook != nil {
		gate.Unlock()
		hook()
		gate.Lock()
		if ctx.Err() != nil {
			gate.Unlock()
			stop()
			return pathRefuse(RefuseLockCanceled, "session lock wait canceled")
		}
	}
	started = true
	gate.Unlock()
	// Disarm wait-cancel release; fn owns the critical section under defer Release.
	if !stop() {
		// AfterFunc ran before started=true — it released; treat as canceled.
		return pathRefuse(RefuseLockCanceled, "session lock wait canceled")
	}
	if ctx.Err() != nil {
		return pathRefuse(RefuseLockCanceled, "session lock wait canceled")
	}
	return fn(l)
}
