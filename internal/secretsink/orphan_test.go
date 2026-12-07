//go:build unix

package secretsink_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
	"tgctl/internal/secretsink"
)

func TestOrphanPreexistingCleaned(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("dirfd publish only on darwin/linux")
	}
	dir := t.TempDir()
	orphan := filepath.Join(dir, secretsink.TempPrefix+"deadbeef")
	if err := os.WriteFile(orphan, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	err := s.Deliver(testOp, testUser, testToken)
	// Pre-existing orphans: refuse (no safe fd-unlink on Linux/Darwin).
	if secretsink.CodeOf(err) != secretsink.CodeOrphanTmp {
		t.Fatalf("got %v want %s", err, secretsink.CodeOrphanTmp)
	}
	if _, err := os.Lstat(orphan); err != nil {
		t.Fatal("orphan must remain (not pathname-unlinked)")
	}
	_ = dest
}

func TestUnlinkOwnedTempRefusesReplacedDirent(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("dirfd publish only on darwin/linux")
	}
	dir := t.TempDir()
	canon, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	dirfd, err := unix.Open(canon, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)

	name := secretsink.TempPrefix + "own"
	fd, err := unix.Openat(dirfd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	// Replace dirent with a different inode (foreign).
	_ = unix.Unlinkat(dirfd, name, 0)
	fd2, err := unix.Openat(dirfd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd2)
	_, _ = unix.Write(fd2, []byte("foreign"))

	err = secretsink.UnlinkOwnedTempForTest(dirfd, name, fd)
	if secretsink.CodeOf(err) != secretsink.CodeOrphanTmp {
		t.Fatalf("got %v want %s", err, secretsink.CodeOrphanTmp)
	}
	// Foreign file must survive.
	raw, err := os.ReadFile(filepath.Join(canon, name))
	if err != nil || string(raw) != "foreign" {
		t.Fatalf("foreign deleted or changed: %q err=%v", raw, err)
	}
}

func TestReadRejectsDirentDetach(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("dirfd publish only on darwin/linux")
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	// Simulate rename-detach: move published aside, install different content.
	aside := dest + ".aside"
	if err := os.Rename(dest, aside); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte(`{"schema_version":1,"operation_id":"other","username":"x","token":"99999:ABCDEFGHIJKLMNOPQRSTUV_zzzz"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Re-deliver expected op — dest exists with mismatch → sink_result_mismatch
	// (not silent success on detached inode).
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeResultMismatch {
		t.Fatalf("got %v want %s", err, secretsink.CodeResultMismatch)
	}
}

func TestReadRejectsExtendedPrefix(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("dirfd publish only on darwin/linux")
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "token.json")
	want, _ := secretsink.NewResult(testOp, testUser, testToken)
	raw, _ := want.MarshalJSONBytes()
	// Write exact match then append junk (simulates concurrent extend left behind).
	if err := os.WriteFile(dest, append(append([]byte{}, raw...), []byte("TRAILING")...), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &secretsink.FileSink{Path: dest}
	err := s.Deliver(testOp, testUser, testToken)
	// Full read → trailing junk → schema invalid (not prefix-match success).
	if secretsink.CodeOf(err) != secretsink.CodeSchemaInvalid {
		t.Fatalf("got %v want %s", err, secretsink.CodeSchemaInvalid)
	}
}
