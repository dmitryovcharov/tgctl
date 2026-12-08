//go:build unix

package usersession_test

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"tgctl/internal/usersession"
)

func TestAcquireSessionLockWaitRecheckAfterAcquire(t *testing.T) {
	// Family: cancel races succeed-acquire — Must release and refuse canceled.
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usersession.Prepare(context.Background(), r); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	usersession.SetAcquireSessionLockForTest(func(rr usersession.Resolved) (*usersession.SessionLock, error) {
		cancel() // cancel between pre-check and return of live lock
		return usersession.AcquireSessionLock(rr)
	})
	defer usersession.SetAcquireSessionLockForTest(nil)

	l, err := usersession.AcquireSessionLockWait(ctx, r)
	if l != nil {
		_ = l.Release()
		t.Fatal("canceled waiter Must not keep a live lock")
	}
	if usersession.CodeOf(err) != usersession.RefuseLockCanceled {
		t.Fatalf("code=%q err=%v want %s", usersession.CodeOf(err), err, usersession.RefuseLockCanceled)
	}
	again, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatalf("false lock after canceled race: %v", err)
	}
	_ = again.Release()
}

func TestWithSessionLockWaitCancelBeforeFnDoesNotProceed(t *testing.T) {
	// Must 6 linearization: cancel at lock-held→fn boundary Must not run fn
	// and Must leave no false lock.
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usersession.Prepare(context.Background(), r); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	usersession.SetWaitBeforeFnHookForTest(func() { cancel() })
	defer usersession.SetWaitBeforeFnHookForTest(nil)

	var ran atomic.Bool
	err = usersession.WithSessionLockWait(ctx, r, func(l *usersession.SessionLock) error {
		ran.Store(true)
		return nil
	})
	if ran.Load() {
		t.Fatal("guarded fn Must not run after cancel")
	}
	if usersession.CodeOf(err) != usersession.RefuseLockCanceled {
		t.Fatalf("code=%q err=%v want %s", usersession.CodeOf(err), err, usersession.RefuseLockCanceled)
	}
	again, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatalf("false lock after cancel-before-fn: %v", err)
	}
	_ = again.Release()
}

func TestWithSessionLockWaitRunsFnWhenLive(t *testing.T) {
	dir := localTemp(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	r, err := usersession.Resolve(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usersession.Prepare(context.Background(), r); err != nil {
		t.Fatal(err)
	}

	var ran atomic.Bool
	err = usersession.WithSessionLockWait(context.Background(), r, func(l *usersession.SessionLock) error {
		if l == nil {
			t.Fatal("nil lock")
		}
		ran.Store(true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ran.Load() {
		t.Fatal("fn Must run when ctx live")
	}
	again, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatalf("lock Must be released after With: %v", err)
	}
	_ = again.Release()
}
