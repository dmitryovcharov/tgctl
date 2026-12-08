//go:build unix

package usersession_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tgctl/internal/usersession"
)

func TestAcquireSessionLockWaitCanceled(t *testing.T) {
	// Must 6: cancel during lock wait → session_lock_canceled, no false lock,
	// waiter does not proceed to hold the lock after cancel.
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
	held, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Release() }()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := usersession.AcquireSessionLockWait(ctx, r)
		errCh <- err
	}()
	time.Sleep(40 * time.Millisecond)
	cancel()
	select {
	case err := <-errCh:
		if usersession.CodeOf(err) != usersession.RefuseLockCanceled {
			t.Fatalf("code=%q err=%v want %s", usersession.CodeOf(err), err, usersession.RefuseLockCanceled)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait cancel timed out")
	}
	_ = held.Release()
	again, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatalf("false lock after cancel: %v", err)
	}
	_ = again.Release()
}

func TestLockCanceledDistinctFromBusy(t *testing.T) {
	if usersession.RefuseLockCanceled == usersession.RefuseBusy {
		t.Fatal("lock canceled Must be Distinct from session_busy")
	}
}
