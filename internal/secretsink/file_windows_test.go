//go:build windows

package secretsink

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

const (
	winTestOp    = "op-1"
	winTestUser  = "mybot"
	winTestToken = "12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz"
)

func TestWindowsFileSinkPublishAndNoReplace(t *testing.T) {
	// Home-based private tree: ancestor ACL checks refuse shared Temp Users ACEs.
	parent := filepath.Join(privateTestDir(t), "out")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := restrictDirUserOnlyForTest(parent); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(parent, "token.json")
	s := &FileSink{Path: dest}
	if err := s.Deliver(winTestOp, winTestUser, winTestToken); err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	want, err := NewResult(winTestOp, winTestUser, winTestToken)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(want) {
		t.Fatalf("published mismatch")
	}
	// Existing dest with different content → Exact no-replace refuse; dest unchanged.
	s2 := &FileSink{Path: dest}
	err = s2.Deliver("op-2", "otherbot", "99999:ABCDEFGHIJKLMNOPQRSTUV_wxyz")
	if CodeOf(err) != CodeDestExists {
		t.Fatalf("code=%q want %q (%v)", CodeOf(err), CodeDestExists, err)
	}
	raw2, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw2) != string(raw) {
		t.Fatalf("dest changed after no-replace refuse")
	}
	// Exact-match existing dest still refuses (no-replace Must on Windows).
	err = s.Deliver(winTestOp, winTestUser, winTestToken)
	if CodeOf(err) != CodeDestExists {
		t.Fatalf("exact-match existing code=%q want %q (%v)", CodeOf(err), CodeDestExists, err)
	}
	raw3, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw3) != string(raw) {
		t.Fatalf("dest changed after exact-match no-replace refuse")
	}
}

func TestWindowsFileSinkUnsupportedFSDouble(t *testing.T) {
	t.Setenv("TGCTL_WINDOWS_FS_DOUBLE", "unsupported")
	parent := filepath.Join(privateTestDir(t), "out")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := restrictDirUserOnlyForTest(parent); err != nil {
		t.Fatal(err)
	}
	s := &FileSink{Path: filepath.Join(parent, "token.json")}
	err := s.Deliver(winTestOp, winTestUser, winTestToken)
	if CodeOf(err) != CodePlatformUnsupported {
		t.Fatalf("code=%q want %q (%v)", CodeOf(err), CodePlatformUnsupported, err)
	}
}

func privateTestDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(home, "tgctl-sink-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := restrictDirUserOnlyForTest(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func restrictDirUserOnlyForTest(abs string) error {
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p,
		windows.GENERIC_READ|windows.GENERIC_WRITE|windows.WRITE_DAC|windows.READ_CONTROL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return applyUserOnlyACL(h)
}
