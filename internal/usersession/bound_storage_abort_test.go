//go:build unix

package usersession

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// LoadSession Must refuse if basename is replaced with a symlink after the
// inode was opened/read (Deny success on a detached inode).
func TestLoadSession_PostReadSymlinkDirentRefuses(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	path := filepath.Join(dir, base)
	body := []byte(`{"Version":1,"Data":{"DC":2}}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	fd, err := unix.Openat(dirfd, base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Replace basename with symlink while fd still holds the old inode.
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	err = refuseDirentMatchesFD(dirfd, base, fd)
	_ = unix.Close(fd)
	if CodeOf(err) != RefuseSymlink {
		t.Fatalf("want symlink refuse after dirent replace, got %v", err)
	}

	// Full LoadSession against symlink path also refuses.
	if _, err := s.LoadSession(context.Background()); CodeOf(err) != RefuseSymlink {
		t.Fatalf("LoadSession want symlink refuse, got %v", err)
	}
}

func abortTestDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", "sess-abort-")
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(abs) })
	return abs
}

// Post-swap abort Must undo a raced symlink at tmp back onto basename before
// refuse — Deny poison-install at base while the symlink is left under tmp.
func TestFailClosedSwapAbort_RestoresRacedSymlink(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.abort"
	prePath := filepath.Join(dir, "pre-session.json")
	if err := os.WriteFile(prePath, []byte(`{"Version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(prePath, &pre); err != nil {
		t.Fatal(err)
	}

	// Simulate post-swap: our new inode at basename, raced symlink displaced to tmp.
	newPath := filepath.Join(dir, base)
	if err := os.WriteFile(newPath, []byte("NEW-SESSION"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "link-target")
	if err := os.WriteFile(target, []byte("target"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, tmpBase)); err != nil {
		t.Fatal(err)
	}

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	fd, err := unix.Openat(dirfd, base, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)

	err = s.failClosedSwapAbort(tmpBase, fd, &pre, nil)
	if CodeOf(err) != RefuseSymlink {
		t.Fatalf("want symlink refuse after undo, got %v", err)
	}

	fi, err := os.Lstat(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("basename Must be restored symlink, mode=%v", fi.Mode())
	}
	// Must not have left a truncated regular file at basename.
	if raw, rerr := os.ReadFile(newPath); rerr == nil && string(raw) == "" {
		t.Fatal("basename Must not be poison-truncated after symlink race abort")
	}
}

// Same undo path for a raced hardlink displaced to tmp.
func TestFailClosedSwapAbort_RestoresRacedHardlink(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.abort"
	prePath := filepath.Join(dir, "pre-session.json")
	if err := os.WriteFile(prePath, []byte(`{"Version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(prePath, &pre); err != nil {
		t.Fatal(err)
	}

	newPath := filepath.Join(dir, base)
	if err := os.WriteFile(newPath, []byte("NEW-SESSION"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other.json")
	hlBody := []byte("hardlinked-keep")
	if err := os.WriteFile(other, hlBody, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(other, filepath.Join(dir, tmpBase)); err != nil {
		t.Skip("hardlink unavailable:", err)
	}

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	fd, err := unix.Openat(dirfd, base, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)

	err = s.failClosedSwapAbort(tmpBase, fd, &pre, nil)
	if CodeOf(err) != RefuseHardlink {
		t.Fatalf("want hardlink refuse after undo, got %v", err)
	}

	var baseSt unix.Stat_t
	if err := unix.Lstat(newPath, &baseSt); err != nil {
		t.Fatal(err)
	}
	if baseSt.Nlink < 2 {
		t.Fatalf("basename Must be restored hardlink, nlink=%d", baseSt.Nlink)
	}
	raw, err := os.ReadFile(newPath)
	if err != nil || string(raw) != string(hlBody) {
		t.Fatalf("hardlink content Must be intact after undo: %q err=%v", raw, err)
	}
}

// When basename is raced away after swap, retire Must not destroy pre; restore
// puts the valid prior session back (Deny ErrNotFound → silent re-login).
func TestRetireDisplaced_RefusesWhenBasenameLost_ThenRestore(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.retire"
	preBody := []byte(`{"Version":1,"Data":{"DC":2,"AuthKey":"keep"}}`)

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	// pre at tmp (displaced), new at base — then unlink base before retire.
	prePath := filepath.Join(dir, tmpBase)
	if err := os.WriteFile(prePath, preBody, 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(prePath, &pre); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(dir, base)
	if err := os.WriteFile(newPath, []byte("NEW"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Openat(dirfd, base, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if err := os.Remove(newPath); err != nil {
		t.Fatal(err)
	}

	err = s.retireDisplacedSession(tmpBase, &pre, fd)
	if err == nil {
		t.Fatal("retire Must refuse when basename no longer names committed fd")
	}
	raw, err := os.ReadFile(prePath)
	if err != nil || string(raw) != string(preBody) {
		t.Fatalf("prior session Must remain intact after refused retire: %q err=%v", raw, err)
	}

	if err := s.restoreDisplacedPre(tmpBase, &pre); err != nil {
		t.Fatalf("restore prior: %v", err)
	}
	raw, err = os.ReadFile(newPath)
	if err != nil || string(raw) != string(preBody) {
		t.Fatalf("basename Must hold restored prior session: %q err=%v", raw, err)
	}
}

// After failed swap with basename removed and tmp replaced by foreign, abort
// Must leave Detectable corrupt at basename (Deny ErrNotFound silent re-login).
func TestFailClosedSwapAbort_AbsentBaseForeignTmp_DetectableCorrupt(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.abort"
	prePath := filepath.Join(dir, "pre-session.json")
	if err := os.WriteFile(prePath, []byte(`{"Version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(prePath, &pre); err != nil {
		t.Fatal(err)
	}

	// Owned new inode (held fd) — not linked at basename.
	owned := filepath.Join(dir, "owned-new")
	if err := os.WriteFile(owned, []byte("NEW"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(owned, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)

	// Foreign at tmp; basename absent (post-swap race).
	if err := os.WriteFile(filepath.Join(dir, tmpBase), []byte(`{"foreign":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	err = s.failClosedSwapAbort(tmpBase, fd, &pre, nil)
	if CodeOf(err) != RefuseCorrupt {
		t.Fatalf("want corrupt refuse, got %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, base))
	if err != nil || len(raw) != 0 {
		t.Fatalf("basename Must be empty detectable corrupt, got %q err=%v", raw, err)
	}
}

// Occupied regular basename → refuse without swap (Deny check≠use swap-over).
func TestRestoreDisplacedPre_RefusesOccupiedRegularWithoutSwap(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.restore"
	preBody := []byte(`{"Version":1,"prior":true}`)
	foreignBody := []byte(`{"Version":1,"foreign":true}`)

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	if err := os.WriteFile(filepath.Join(dir, tmpBase), preBody, 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, tmpBase), &pre); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, base), foreignBody, 0o600); err != nil {
		t.Fatal(err)
	}

	err = s.restoreDisplacedPre(tmpBase, &pre)
	if CodeOf(err) != RefuseCorrupt {
		t.Fatalf("want corrupt refuse for occupied basename, got %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, base))
	if err != nil || string(raw) != string(foreignBody) {
		t.Fatalf("basename Must stay foreign valid: %q err=%v", raw, err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, tmpBase))
	if err != nil || string(raw) != string(preBody) {
		t.Fatalf("prior Must stay under tmp: %q err=%v", raw, err)
	}
}

// restore Must refuse a raced symlink at basename without swapping it away.
func TestRestoreDisplacedPre_RefusesSymlinkDestWithoutReplace(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.restore"
	preBody := []byte(`{"Version":1,"prior":true}`)

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	if err := os.WriteFile(filepath.Join(dir, tmpBase), preBody, 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, tmpBase), &pre); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "link-target")
	if err := os.WriteFile(target, []byte("t"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, base)); err != nil {
		t.Fatal(err)
	}

	err = s.restoreDisplacedPre(tmpBase, &pre)
	if CodeOf(err) != RefuseSymlink {
		t.Fatalf("want symlink refuse without replace, got %v", err)
	}
	fi, err := os.Lstat(filepath.Join(dir, base))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("basename Must remain symlink, mode=%v err=%v", fi, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, tmpBase))
	if err != nil || string(raw) != string(preBody) {
		t.Fatalf("prior Must stay intact under tmp: %q err=%v", raw, err)
	}
}

// Basename absent but tmp still Exact pre → restore prior then refuse.
func TestFailClosedSwapAbort_AbsentBaseRestoresPre(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.abort"
	preBody := []byte(`{"Version":1,"prior":true}`)

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	if err := os.WriteFile(filepath.Join(dir, tmpBase), preBody, 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, tmpBase), &pre); err != nil {
		t.Fatal(err)
	}
	owned := filepath.Join(dir, "owned-new")
	if err := os.WriteFile(owned, []byte("NEW"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(owned, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)

	err = s.failClosedSwapAbort(tmpBase, fd, &pre, nil)
	if err == nil {
		t.Fatal("expected refuse after restore")
	}
	raw, rerr := os.ReadFile(filepath.Join(dir, base))
	if rerr != nil || string(raw) != string(preBody) {
		t.Fatalf("basename Must hold restored prior: %q err=%v", raw, rerr)
	}
}

// Successful retire Must not destroy prior bytes (check≠use destroy race).
func TestRetireDisplaced_DoesNotDestroyPrior(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := "session.json"
	tmpBase := base + ".tmp.keep"
	preBody := []byte(`{"Version":1,"keep":true}`)

	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: base}

	if err := os.WriteFile(filepath.Join(dir, tmpBase), preBody, 0o600); err != nil {
		t.Fatal(err)
	}
	var pre unix.Stat_t
	if err := unix.Stat(filepath.Join(dir, tmpBase), &pre); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, base), []byte("NEW"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Openat(dirfd, base, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)

	if err := s.retireDisplacedSession(tmpBase, &pre, fd); err != nil {
		t.Fatalf("retire verify: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, tmpBase))
	if err != nil || string(raw) != string(preBody) {
		t.Fatalf("prior Must remain intact after retire verify: %q err=%v", raw, err)
	}
}

// Foreign regular at basename Must not be truncated (preserve valid session).
func TestNeutralizeForeignBasename_PreservesForeignRegular(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: "session.json"}

	owned := filepath.Join(dir, "owned.tmp")
	if err := os.WriteFile(owned, []byte("owned-new"), 0o600); err != nil {
		t.Fatal(err)
	}
	ownedFD, err := unix.Open(owned, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(ownedFD)

	foreignBody := []byte(`{"Version":1,"Data":{"DC":2,"AuthKey":"foreign-valid"}}`)
	if err := os.WriteFile(filepath.Join(dir, "session.json"), foreignBody, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.neutralizeForeignBasename(ownedFD); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil || string(raw) != string(foreignBody) {
		t.Fatalf("foreign valid session Must be preserved, got %q err=%v", raw, err)
	}
}

func TestEnsureDetectableCorruptBasename_CreatesEmptyWhenAbsent(t *testing.T) {
	dir := abortTestDir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	dirfd, err := openDirNoFollowWalk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dirfd)
	s := &BoundStorage{dirfd: dirfd, base: "session.json"}
	if err := s.ensureDetectableCorruptBasename(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil || len(raw) != 0 {
		t.Fatalf("want empty detectable corrupt file, got %q err=%v", raw, err)
	}
	// Second call Must not replace.
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.ensureDetectableCorruptBasename(); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil || string(raw) != "keep" {
		t.Fatalf("Must not replace existing dirent: %q err=%v", raw, err)
	}
}
