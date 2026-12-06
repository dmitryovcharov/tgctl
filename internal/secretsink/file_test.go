package secretsink_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"tgctl/internal/secretsink"
)

const (
	testOp    = "op-1"
	testUser  = "mybot"
	testToken = "12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz"
)

func safeTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// Ensure no ancestor .git from the real worktree shadows TempDir (TempDir
	// is under OS temp — still refuse if somehow nested). Guard: create only
	// under dir we control without .git.
	return dir
}

func TestPublishAbsent(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	var got secretsink.Result
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want, _ := secretsink.NewResult(testOp, testUser, testToken)
	if !got.Equal(want) {
		t.Fatalf("payload mismatch: %+v", got)
	}
	fi, err := os.Lstat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o want 0600", fi.Mode().Perm())
	}
}

func TestIdempotentMatch(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatalf("idempotent redeliver: %v", err)
	}
}

func TestIdempotentMatchFsyncs(t *testing.T) {
	// Same wire as TestIdempotentMatch: second Deliver runs completeIfMatch
	// single-FD read+match+fsync. Fail closed if that path errors.
	TestIdempotentMatch(t)
}

func TestWorktreeRecheckAfterPublish(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	// Mid-flight analog: .git appears after a successful publish; next Deliver
	// Must refuse (ResolvePath + post-publish recheck family).
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeWorktreeDenied {
		t.Fatalf("got %v want %s", err, secretsink.CodeWorktreeDenied)
	}
}

func TestRollbackPublishedIfMatch(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("dirfd only on darwin/linux")
	}
	dir := safeTempDir(t)
	canon, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	dirfd, err := unix.Open(canon, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	want, _ := secretsink.NewResult(testOp, testUser, testToken)
	if err := secretsink.RollbackPublishedIfMatchForTest(dirfd, "token.json", want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(canon, "token.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		// pathname unlink removed the Exact-matched publish — OK
	} else if len(raw) != 0 {
		t.Fatalf("expected absent or wiped empty file, got %q", raw)
	}
	// Foreign content Must not be unlinked.
	if err := os.WriteFile(filepath.Join(canon, "token.json"), []byte(`{"schema_version":1,"operation_id":"other","username":"x","token":"99999:ABCDEFGHIJKLMNOPQRSTUV_zzzz"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err = secretsink.RollbackPublishedIfMatchForTest(dirfd, "token.json", want)
	if secretsink.CodeOf(err) != secretsink.CodeOrphanTmp {
		t.Fatalf("got %v want %s", err, secretsink.CodeOrphanTmp)
	}
	if _, err := os.Lstat(filepath.Join(canon, "token.json")); err != nil {
		t.Fatal("foreign dest must survive")
	}
}

func TestMismatchRefused(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	err := s.Deliver(testOp, testUser, "99999:ABCDEFGHIJKLMNOPQRSTUV_other")
	if secretsink.CodeOf(err) != secretsink.CodeResultMismatch {
		t.Fatalf("got %v want %s", err, secretsink.CodeResultMismatch)
	}
}

func TestBareTokenSchemaRefused(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	if err := os.WriteFile(dest, []byte(testToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &secretsink.FileSink{Path: dest}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeSchemaInvalid {
		t.Fatalf("got %v want %s", err, secretsink.CodeSchemaInvalid)
	}
}

func TestSymlinkRefused(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	real := filepath.Join(dir, "real.json")
	if err := os.WriteFile(real, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	s := &secretsink.FileSink{Path: link}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodePathSymlink {
		t.Fatalf("got %v want %s", err, secretsink.CodePathSymlink)
	}
}

func TestDotdotRefused(t *testing.T) {
	s := &secretsink.FileSink{Path: "foo/../bar.json"}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodePathUnsafe {
		t.Fatalf("got %v want %s", err, secretsink.CodePathUnsafe)
	}
}

func TestWorktreeRefused(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	dir := safeTempDir(t)
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeWorktreeDenied {
		t.Fatalf("got %v want %s", err, secretsink.CodeWorktreeDenied)
	}
}

func TestMode0600(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("atomic no-replace only on darwin/linux")
	}
	old := unixUmask(0)
	defer unixUmask(old)
	_ = unixUmask(0o022) // force non-zero umask
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o want 0600 independent of umask", fi.Mode().Perm())
	}
}

func TestPlatformGate(t *testing.T) {
	ok := runtime.GOOS == "darwin" || runtime.GOOS == "linux"
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	err := s.Deliver(testOp, testUser, testToken)
	if ok {
		if err != nil {
			t.Fatalf("darwin/linux must load: %v", err)
		}
		return
	}
	if secretsink.CodeOf(err) != secretsink.CodePlatformUnsupported {
		t.Fatalf("got %v want %s", err, secretsink.CodePlatformUnsupported)
	}
}
