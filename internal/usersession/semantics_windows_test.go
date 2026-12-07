//go:build windows

package usersession_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tgctl/internal/usersession"
)

func privateTestDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(home, "tgctl-sess-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestWindowsPrepareLockHappy(t *testing.T) {
	// Home-based private tree: ancestor ACL checks refuse shared Temp Users ACEs.
	dir := filepath.Join(privateTestDir(t), "sess")
	sess := filepath.Join(dir, "session.json")
	r, err := usersession.Resolve(sess)
	if err != nil {
		t.Fatal(err)
	}
	cls, err := usersession.Prepare(context.Background(), r)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if cls != usersession.SessionAbsent {
		t.Fatalf("class=%v want absent", cls)
	}
	lock, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer lock.Release()

	_, err = usersession.AcquireSessionLock(r)
	if usersession.CodeOf(err) != usersession.RefuseBusy {
		t.Fatalf("second lock code=%q want %q (%v)", usersession.CodeOf(err), usersession.RefuseBusy, err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	lock2, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatalf("re-acquire after release: %v", err)
	}
	_ = lock2.Release()
}

func TestWindowsJunctionSessionDirRefuse(t *testing.T) {
	root := privateTestDir(t)
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	junc := filepath.Join(root, "junc")
	// Directory junction typically works without SeCreateSymbolicLinkPrivilege.
	cmd := exec.Command("cmd", "/c", "mklink", "/J", junc, realDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("mklink /J unavailable: %v (%s)", err, out)
	}
	sess := filepath.Join(junc, "session.json")
	r, err := usersession.Resolve(sess)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseReparse {
		t.Fatalf("Prepare via junction code=%q want %q (%v)", usersession.CodeOf(err), usersession.RefuseReparse, err)
	}
	_, err = usersession.OpenBoundStorage(r)
	if usersession.CodeOf(err) != usersession.RefuseReparse {
		t.Fatalf("OpenBoundStorage via junction code=%q want %q (%v)", usersession.CodeOf(err), usersession.RefuseReparse, err)
	}
}

func TestWindowsUnsupportedFSDouble(t *testing.T) {
	t.Setenv("TGCTL_WINDOWS_FS_DOUBLE", "unsupported")
	dir := filepath.Join(privateTestDir(t), "sess")
	r, err := usersession.Resolve(filepath.Join(dir, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = usersession.Prepare(context.Background(), r)
	if usersession.CodeOf(err) != usersession.RefuseUnsupportedFS {
		t.Fatalf("code=%q want %q (%v)", usersession.CodeOf(err), usersession.RefuseUnsupportedFS, err)
	}
}

func TestWindowsDotDotRefuse(t *testing.T) {
	_, err := usersession.Resolve(`C:\tgctl\..\evil\session.json`)
	if usersession.CodeOf(err) != usersession.RefuseUnsafePath {
		t.Fatalf("code=%q want %q (%v)", usersession.CodeOf(err), usersession.RefuseUnsafePath, err)
	}
}
