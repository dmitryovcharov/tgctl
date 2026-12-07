//go:build unix

package usersession_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tgctl/internal/config"
	"tgctl/internal/usersession"
)

func TestAcquireSessionLock_SecondBusy(t *testing.T) {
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
	a, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Release()
	_, err = usersession.AcquireSessionLock(r)
	if usersession.CodeOf(err) != usersession.RefuseBusy {
		t.Fatalf("want session_busy, got %v", err)
	}
}

func TestAcquireSessionLock_ReleaseAllowsAcquire(t *testing.T) {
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
	a, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Release(); err != nil {
		t.Fatal(err)
	}
	b, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = b.Release()
}

func TestLogin_DryRunSkipsLock(t *testing.T) {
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
	defer held.Release()

	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		DryRun: true,
	})
	if res.Status != "success" || res.Code != usersession.CodeDryRunPlan {
		t.Fatalf("dry-run Must succeed without lock, got %+v", res)
	}
	lockPath := filepath.Join(dir, usersession.LockFileName("session.json"))
	// Held lock file may exist from Acquire; dry-run Must not block on it.
	_ = lockPath
}

func TestLogin_BusyWhenLockHeld(t *testing.T) {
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
	defer held.Release()

	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		Interactive: false,
	})
	if res.Status != "refused" || res.Code != usersession.RefuseBusy {
		t.Fatalf("want session_busy, got %+v", res)
	}
}

func TestForceUnlock_JournalsAndCannotStealLive(t *testing.T) {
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
	defer held.Release()

	var buf bytes.Buffer
	res := usersession.Login(context.Background(), usersession.Options{
		Creds: config.Creds{
			APIID:       "1",
			APIHash:     "0123456789abcdef0123456789abcdef",
			SessionPath: path,
		},
		ForceUnlock: true,
		Journal:     &buf,
		Interactive: false,
	})
	if !strings.Contains(buf.String(), "force-unlock requested") {
		t.Fatalf("want force-unlock journal, got %q", buf.String())
	}
	if res.Code != usersession.RefuseBusy {
		t.Fatalf("force-unlock Must not steal live flock, got %+v", res)
	}
}

func TestLockMechanismIsFlock(t *testing.T) {
	// Contract probe: lock file basename + Acquire uses flock (busy on second).
	if usersession.LockFileName("session.json") != "session.json.lock" {
		t.Fatal("unexpected lock basename")
	}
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
	a, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Release()
	fi, err := os.Lstat(filepath.Join(dir, "session.json.lock"))
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("flock target Must be regular lock file: %v", err)
	}
	// No companion PID file as sole safety.
	if _, err := os.Lstat(filepath.Join(dir, "session.json.pid")); !os.IsNotExist(err) {
		t.Fatal("Deny PID-file-only lock SSOT")
	}
}
