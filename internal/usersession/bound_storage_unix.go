//go:build unix

package usersession

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gotd/td/session"
	"golang.org/x/sys/unix"
)

// BoundStorage is session.Storage that Load/Store only via openat on a held
// directory fd with O_NOFOLLOW — Deny path-based gotd FileStorage for the
// login write path (TOCTOU between Prepare and update).
type BoundStorage struct {
	dirfd int
	base  string
}

// openDirNoFollowWalk opens absDir by walking each path component with
// openat(..., O_NOFOLLOW|O_DIRECTORY). Any symlink component → RefuseSymlink.
// ".." components are refused before Clean (Deny lexical symlink/../x bypass).
func openDirNoFollowWalk(absDir string) (int, error) {
	if err := refuseDotDotComponents(absDir); err != nil {
		return -1, err
	}
	absDir = filepath.Clean(absDir)
	if !filepath.IsAbs(absDir) {
		return -1, pathRefuse(RefuseUnsafePath, "session dir must be absolute")
	}
	if absDir == string(filepath.Separator) {
		return -1, pathRefuse(RefuseUnsafePath, "session at filesystem root")
	}

	dirfd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, pathRefuse(RefuseUnsafePath, err.Error())
	}

	parts := strings.Split(absDir, string(filepath.Separator))
	built := string(filepath.Separator)
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			_ = unix.Close(dirfd)
			return -1, pathRefuse(RefuseUnsafePath, "session path must not contain .. components")
		}
		built = filepath.Join(built, part)
		nfd, err := unix.Openat(dirfd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		_ = unix.Close(dirfd)
		if err != nil {
			// Darwin may surface ENOTDIR/"not a directory" for O_DIRECTORY|O_NOFOLLOW
			// on a symlink component; Lstat distinguishes symlink vs other failures.
			if errors.Is(err, unix.ELOOP) {
				return -1, pathRefuse(RefuseSymlink, built)
			}
			if fi, lerr := os.Lstat(built); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
				return -1, pathRefuse(RefuseSymlink, built)
			}
			return -1, pathRefuse(RefuseUnsafePath, err.Error())
		}
		dirfd = nfd
	}
	return dirfd, nil
}

// OpenBoundStorage opens AbsDir via a no-follow component walk and returns
// storage bound to that fd. Caller Must Close.
func OpenBoundStorage(r Resolved) (*BoundStorage, error) {
	fi, err := os.Lstat(r.AbsDir)
	if err != nil {
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, pathRefuse(RefuseSymlink, r.AbsDir)
	}
	if !fi.IsDir() {
		return nil, pathRefuse(RefuseUnsafePath, "session parent is not a directory")
	}

	dirfd, err := openDirNoFollowWalk(r.AbsDir)
	if err != nil {
		return nil, err
	}
	// Mode Must be verified on the held fd (Deny Lstat-only check≠use / TOCTOU).
	var st unix.Stat_t
	if err := unix.Fstat(dirfd, &st); err != nil {
		_ = unix.Close(dirfd)
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		_ = unix.Close(dirfd)
		return nil, pathRefuse(RefuseUnsafePath, "session parent is not a directory")
	}
	if err := refuseExactMode(uint32(st.Mode), 0o700, RefuseDirMode, "session dir mode must be Exact 0700"); err != nil {
		_ = unix.Close(dirfd)
		return nil, err
	}
	return &BoundStorage{dirfd: dirfd, base: r.Base}, nil
}

// Close releases the directory fd.
func (s *BoundStorage) Close() error {
	if s == nil || s.dirfd < 0 {
		return nil
	}
	err := unix.Close(s.dirfd)
	s.dirfd = -1
	return err
}

func refuseBadStat(st *unix.Stat_t, base string) error {
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return pathRefuse(RefuseSymlink, base)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return pathRefuse(RefuseUnsafePath, "session is not a regular file")
	}
	if st.Nlink > 1 {
		return pathRefuse(RefuseHardlink, base)
	}
	return nil
}

// modeExactMask includes setuid/setgid/sticky — Deny accepting 04600 as 0600.
const modeExactMask = 0o7777

func refuseExactMode(mode uint32, want uint32, code, msg string) error {
	if mode&modeExactMask != want {
		return pathRefuse(code, msg)
	}
	return nil
}

func refuseSessionFileMode0600(st *unix.Stat_t) error {
	return refuseExactMode(uint32(st.Mode), 0o600, RefuseFileMode, "session file mode must be Exact 0600")
}

// refuseExistingSessionAt inspects basename via fstatat (no open) so FIFO/device
// paths refuse without blocking (Deny open-then-Fstat hang on named pipes).
// Returns (exists, st, err). st is meaningful only when exists && err == nil.
func (s *BoundStorage) refuseExistingSessionAt() (bool, unix.Stat_t, error) {
	var st unix.Stat_t
	err := unix.Fstatat(s.dirfd, s.base, &st, unix.AT_SYMLINK_NOFOLLOW)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return false, st, nil
		}
		return false, st, pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := refuseBadStat(&st, s.base); err != nil {
		return true, st, err
	}
	return true, st, nil
}

func refuseBadSessionFD(fd int, base string) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	return refuseBadStat(&st, base)
}

func refuseSessionFDMode0600(fd int) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	return refuseSessionFileMode0600(&st)
}

// refuseSameFileIdentity ensures the opened fd is the same inode inspected by
// fstatat (Deny rename/replace between check and open).
func refuseSameFileIdentity(pre *unix.Stat_t, fd int) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if st.Dev != pre.Dev || st.Ino != pre.Ino {
		return pathRefuse(RefuseUnsafePath, "session file identity changed between check and open")
	}
	return nil
}

// LoadSession implements session.Storage.
func (s *BoundStorage) LoadSession(_ context.Context) ([]byte, error) {
	exists, st, err := s.refuseExistingSessionAt()
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, session.ErrNotFound
	}
	if err := refuseSessionFileMode0600(&st); err != nil {
		return nil, err
	}
	// Regular file confirmed — open without FIFO hang risk; still O_NOFOLLOW.
	fd, err := unix.Openat(s.dirfd, s.base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, pathRefuse(RefuseSymlink, s.base)
		}
		return nil, err
	}
	if err := refuseBadSessionFD(fd, s.base); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	if err := refuseSameFileIdentity(&st, fd); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	// Re-check mode on the opened fd (Deny fstatat→openat mode TOCTOU).
	if err := refuseSessionFDMode0600(fd); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	f := os.NewFile(uintptr(fd), s.base)
	raw, err := io.ReadAll(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	// Basename Must still name the inode we read (Deny success on a detached
	// inode while path is now symlink/hardlink/foreign — check≠use after read).
	if err := refuseDirentMatchesFD(s.dirfd, s.base, fd); err != nil {
		_ = f.Close()
		return nil, err
	}
	_ = f.Close()
	return raw, nil
}

// memSession is a one-shot session.Storage for parsing existing bytes.
type memSession struct{ raw []byte }

func (m *memSession) LoadSession(context.Context) ([]byte, error) {
	if len(m.raw) == 0 {
		return nil, session.ErrNotFound
	}
	return m.raw, nil
}

func (m *memSession) StoreSession(context.Context, []byte) error {
	return pathRefuse(RefuseUnsafePath, "memSession is read-only")
}

// poisonSessionBasename truncates basename only when it still names ownedFD's
// inode. Foreign regular files are handled by neutralizeForeignBasename.
func (s *BoundStorage) poisonSessionBasename(ownedFD int) error {
	var ownedSt unix.Stat_t
	if err := unix.Fstat(ownedFD, &ownedSt); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	fd, err := unix.Openat(s.dirfd, s.base, unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		// Symlink/other at basename: refuse without unlinking (may not be ours).
		return nil
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if st.Dev != ownedSt.Dev || st.Ino != ownedSt.Ino {
		return nil
	}
	if err := refuseBadSessionFD(fd, s.base); err != nil {
		return nil
	}
	if err := unix.Ftruncate(fd, 0); err != nil {
		return err
	}
	return unix.Fsync(fd)
}

// neutralizeForeignBasename intentionally does not mutate foreign basenames.
// Ftruncate of a raced-in regular file can destroy a valid session (Deny
// update-must-preserve-valid-session). Owned inode → poisonSessionBasename;
// absent → ensureDetectableCorruptBasename; symlink/hardlink → Load refuses.
func (s *BoundStorage) neutralizeForeignBasename(ownedFD int) error {
	_ = ownedFD
	return nil
}

// unlinkOwnedTemp intentionally does not Unlinkat by name: Fstatat→Unlinkat is
// TOCTOU (foreign session can replace the dirent). Owned inode cleanup is via
// closing fd / successful rename away from tmp; leaked temps are preferred to
// deleting a raced-in valid session.
func unlinkOwnedTemp(dirfd int, name string, fd int) {
	_, _, _ = dirfd, name, fd
}

// retireDisplacedSession verifies post-swap bind without destroying prior.
// Exact pre may remain under tmpBase (leak). Ftruncate/Unlinkat after a
// basename identity check is check≠use: a concurrent rename/unlink of
// basename can destroy the last valid session while leaving basename absent
// → Load ErrNotFound → silent re-login. Prefer intact prior (restorable) or
// ensureDetectableCorruptBasename over destructive retire.
func (s *BoundStorage) retireDisplacedSession(tmpBase string, pre *unix.Stat_t, committedFD int) error {
	if err := refuseDirentMatchesFD(s.dirfd, s.base, committedFD); err != nil {
		return err
	}
	var st unix.Stat_t
	err := unix.Fstatat(s.dirfd, tmpBase, &st, unix.AT_SYMLINK_NOFOLLOW)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return nil // foreign/unsafe tmp — leave it
	}
	if st.Dev != pre.Dev || st.Ino != pre.Ino {
		return nil
	}
	_ = refuseBadStat(&st, tmpBase) // best-effort classify; never mutate
	// Intentionally no Ftruncate / Unlinkat of prior (see doc comment).
	return nil
}

// restoreDisplacedPre restores Exact pre to basename only when basename is
// vacant (EXCL rename). Never name-swaps over an existing dest — that is
// check≠use with symlink/foreign replacement between Fstatat and swap, and can
// install a substituted tmp inode at basename. Occupied/unsafe dest → refuse
// without mutation (prior remains under tmp).
func (s *BoundStorage) restoreDisplacedPre(tmpBase string, pre *unix.Stat_t) error {
	fd, err := unix.Openat(s.dirfd, tmpBase, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return pathRefuse(RefuseSymlink, tmpBase)
		}
		return pathRefuse(RefuseUnsafePath, "prior session missing during restore: "+err.Error())
	}
	defer unix.Close(fd)
	var tmpSt unix.Stat_t
	if err := unix.Fstat(fd, &tmpSt); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if tmpSt.Dev != pre.Dev || tmpSt.Ino != pre.Ino {
		return pathRefuse(RefuseUnsafePath, "prior session identity changed during restore")
	}
	if err := refuseBadStat(&tmpSt, tmpBase); err != nil {
		return err
	}

	var baseSt unix.Stat_t
	berr := unix.Fstatat(s.dirfd, s.base, &baseSt, unix.AT_SYMLINK_NOFOLLOW)
	if berr == nil {
		if err := refuseBadStat(&baseSt, s.base); err != nil {
			return err
		}
		return pathRefuse(RefuseCorrupt, "session basename occupied during restore; Deny swap-over")
	}
	if !errors.Is(berr, unix.ENOENT) {
		return pathRefuse(RefuseUnsafePath, berr.Error())
	}
	// Vacant basename — re-bind source dirent to held pre, then EXCL install.
	if err := refuseDirentMatchesFD(s.dirfd, tmpBase, fd); err != nil {
		return err
	}
	if err := commitSessionRename(s.dirfd, tmpBase, s.base, true); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return pathRefuse(RefuseCorrupt, "session basename appeared during restore; Deny overwrite")
		}
		return pathRefuse(RefuseUnsafePath, "failed to restore prior session: "+err.Error())
	}
	var restored unix.Stat_t
	if err := unix.Fstatat(s.dirfd, s.base, &restored, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if restored.Dev != pre.Dev || restored.Ino != pre.Ino {
		return pathRefuse(RefuseUnsafePath, "prior session restore did not bind basename")
	}
	return nil
}

// ensureDetectableCorruptBasename creates an empty 0600 regular file at basename
// when absent — Load/Store then RefuseCorrupt (Deny ErrNotFound → silent re-login).
// Never replaces an existing dirent.
func (s *BoundStorage) ensureDetectableCorruptBasename() error {
	fd, err := unix.Openat(
		s.dirfd,
		s.base,
		unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC,
		0o600,
	)
	if err != nil {
		if errors.Is(err, unix.EEXIST) {
			return nil
		}
		if errors.Is(err, unix.ELOOP) {
			return nil // symlink at base — Load refuses symlink
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer unix.Close(fd)
	_ = unix.Fsync(fd)
	return nil
}

// refuseDirentMatchesFD ensures basename still names the inode held by fd
// after renameat (Deny path replace leaving success on an orphaned write).
func refuseDirentMatchesFD(dirfd int, base string, fd int) error {
	var pathSt unix.Stat_t
	if err := unix.Fstatat(dirfd, base, &pathSt, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := refuseBadStat(&pathSt, base); err != nil {
		return err
	}
	if err := refuseSessionFileMode0600(&pathSt); err != nil {
		return err
	}
	return refuseSameFileIdentity(&pathSt, fd)
}

// refuseCorruptExistingBeforeStore Deny replace of corrupt/ambiguous/empty
// existing session bytes (silent re-login).
func (s *BoundStorage) refuseCorruptExistingBeforeStore(ctx context.Context, pre *unix.Stat_t) error {
	fd, err := unix.Openat(s.dirfd, s.base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return pathRefuse(RefuseSymlink, s.base)
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := refuseBadSessionFD(fd, s.base); err != nil {
		_ = unix.Close(fd)
		return err
	}
	if err := refuseSameFileIdentity(pre, fd); err != nil {
		_ = unix.Close(fd)
		return err
	}
	if err := refuseSessionFDMode0600(fd); err != nil {
		_ = unix.Close(fd)
		return err
	}
	f := os.NewFile(uintptr(fd), s.base)
	raw, err := io.ReadAll(f)
	if err != nil {
		_ = f.Close()
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := refuseDirentMatchesFD(s.dirfd, s.base, fd); err != nil {
		_ = f.Close()
		return err
	}
	_ = f.Close()
	if len(raw) == 0 {
		// Empty existing file is ambiguous (e.g. crash after Ftruncate) — Deny silent re-login.
		return pathRefuse(RefuseCorrupt, "existing session empty or ambiguous; Deny silent overwrite")
	}
	loader := session.Loader{Storage: &memSession{raw: raw}}
	data, err := loader.Load(ctx)
	if err != nil || data == nil || len(data.AuthKey) == 0 {
		return pathRefuse(RefuseCorrupt, "existing session corrupt or ambiguous; Deny silent overwrite")
	}
	return nil
}

// refuseDestReadyForRename re-checks basename immediately before commit.
// exists → dest Must still be the inspected Dev+Ino (Deny rename-over symlink/hardlink/swap).
// !exists → dest Must still be absent (Deny rename-over raced empty/corrupt/unsafe).
func (s *BoundStorage) refuseDestReadyForRename(exists bool, pre *unix.Stat_t) error {
	var cur unix.Stat_t
	err := unix.Fstatat(s.dirfd, s.base, &cur, unix.AT_SYMLINK_NOFOLLOW)
	if !exists {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		if err != nil {
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
		// Dirent appeared after initial absence — Deny silent overwrite.
		if e := refuseBadStat(&cur, s.base); e != nil {
			return e
		}
		return pathRefuse(RefuseCorrupt, "session appeared before rename; Deny silent overwrite")
	}
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return pathRefuse(RefuseUnsafePath, "session disappeared before rename")
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := refuseBadStat(&cur, s.base); err != nil {
		return err
	}
	if err := refuseSessionFileMode0600(&cur); err != nil {
		return err
	}
	if cur.Dev != pre.Dev || cur.Ino != pre.Ino {
		return pathRefuse(RefuseUnsafePath, "session identity changed before rename")
	}
	return nil
}

// failClosedSwapAbort handles a displaced-identity mismatch after swap.
// Prefer undo (swap-back) so basename is restored before refuse — Deny
// poison-install at base while a raced symlink/hardlink/foreign dirent is left
// under tmp (mutate-then-refuse). Never Unlinkat by name.
func (s *BoundStorage) failClosedSwapAbort(tmpBase string, fd int, pre *unix.Stat_t, displacedErr error) error {
	var fdSt unix.Stat_t
	if err := unix.Fstat(fd, &fdSt); err != nil {
		return pathRefuse(RefuseUnsafePath, "session fd unstatable during abort: "+err.Error())
	}

	var baseSt, tmpSt unix.Stat_t
	baseOK := unix.Fstatat(s.dirfd, s.base, &baseSt, unix.AT_SYMLINK_NOFOLLOW) == nil
	tmpOK := unix.Fstatat(s.dirfd, tmpBase, &tmpSt, unix.AT_SYMLINK_NOFOLLOW) == nil

	sameInode := func(a, b *unix.Stat_t) bool {
		return a.Dev == b.Dev && a.Ino == b.Ino
	}
	refuseAfterUndo := func(restored *unix.Stat_t) error {
		if e := refuseBadStat(restored, s.base); e != nil {
			return e
		}
		if e := refuseSessionFileMode0600(restored); e != nil {
			return e
		}
		if displacedErr != nil {
			return pathRefuse(RefuseUnsafePath, "displaced session unreadable after swap")
		}
		return pathRefuse(RefuseUnsafePath, "session destination changed during swap; Deny overwrite")
	}

	// If tmp still holds the inspected pre session and base still names fd,
	// restore pre to basename (owned swap-back), then drop our inode at tmp.
	if baseOK && tmpOK && sameInode(&baseSt, &fdSt) && sameInode(&tmpSt, pre) {
		if err := commitSessionSwap(s.dirfd, tmpBase, s.base); err == nil {
			var restored unix.Stat_t
			if unix.Fstatat(s.dirfd, s.base, &restored, unix.AT_SYMLINK_NOFOLLOW) == nil && sameInode(&restored, pre) {
				unlinkOwnedTemp(s.dirfd, tmpBase, fd)
				return refuseAfterUndo(&restored)
			}
		}
	}

	// Raced dirent at tmp (symlink / hardlink / foreign regular): undo install
	// so basename is Exact the raced inode again. Deny leaving our (or poisoned)
	// inode at base while the unsafe dirent sits under the temporary name.
	if baseOK && tmpOK && sameInode(&baseSt, &fdSt) && !sameInode(&tmpSt, &fdSt) {
		raced := tmpSt
		if err := commitSessionSwap(s.dirfd, tmpBase, s.base); err == nil {
			var restored unix.Stat_t
			if unix.Fstatat(s.dirfd, s.base, &restored, unix.AT_SYMLINK_NOFOLLOW) == nil && sameInode(&restored, &raced) {
				unlinkOwnedTemp(s.dirfd, tmpBase, fd)
				return refuseAfterUndo(&restored)
			}
		}
	}

	// Basename absent but tmp still holds Exact pre — restore prior (EXCL rename).
	// Deny leaving vacant basename after failed swap (ErrNotFound → silent re-login).
	if !baseOK && tmpOK && sameInode(&tmpSt, pre) {
		if err := s.restoreDisplacedPre(tmpBase, pre); err == nil {
			var restored unix.Stat_t
			if unix.Fstatat(s.dirfd, s.base, &restored, unix.AT_SYMLINK_NOFOLLOW) == nil && sameInode(&restored, pre) {
				unlinkOwnedTemp(s.dirfd, tmpBase, fd)
				return refuseAfterUndo(&restored)
			}
		}
	}

	// Undo unavailable — poison only our held inode when basename still names it
	// (Detectable empty/corrupt). Last resort; preferred path is swap-back above.
	if baseOK && sameInode(&baseSt, &fdSt) {
		if err := unix.Ftruncate(fd, 0); err != nil {
			return pathRefuse(RefuseUnsafePath, "session abort poison failed: "+err.Error())
		}
		_ = unix.Fsync(fd)
	} else if baseOK && !sameInode(&baseSt, &fdSt) {
		// Foreign regular at basename after failed abort paths — neutralize.
		_ = s.neutralizeForeignBasename(fd)
	}

	// Drop tmp name only when it still names our fd inode — never a foreign/valid session.
	unlinkOwnedTemp(s.dirfd, tmpBase, fd)

	// If basename still absent (tmp replaced with foreign + base removed), install
	// empty Detectable corrupt — Deny session.ErrNotFound silent re-login.
	_ = s.ensureDetectableCorruptBasename()

	if displacedErr != nil {
		return pathRefuse(RefuseCorrupt, "displaced session unreadable after swap; Deny silent re-login")
	}
	return pathRefuse(RefuseCorrupt, "session destination changed during swap; Deny silent re-login")
}

// StoreSession implements session.Storage.
// Writes via O_EXCL temp + commit rename on the held dirfd.
// Destination is revalidated immediately before rename (and no-replace when absent).
func (s *BoundStorage) StoreSession(ctx context.Context, data []byte) error {
	exists, st, err := s.refuseExistingSessionAt()
	if err != nil {
		return err
	}
	if exists {
		if err := refuseSessionFileMode0600(&st); err != nil {
			return err
		}
		if err := s.refuseCorruptExistingBeforeStore(ctx, &st); err != nil {
			return err
		}
	}

	tmpBase := fmt.Sprintf("%s.tmp.%d.%d", s.base, os.Getpid(), time.Now().UnixNano())
	fd, err := unix.Openat(
		s.dirfd,
		tmpBase,
		unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC,
		0o600,
	)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return pathRefuse(RefuseSymlink, tmpBase)
		}
		if errors.Is(err, unix.EEXIST) {
			return pathRefuse(RefuseUnsafePath, "session temp create raced")
		}
		return err
	}
	tmpLive := true
	defer func() {
		if tmpLive {
			unlinkOwnedTemp(s.dirfd, tmpBase, fd)
		}
		_ = unix.Close(fd)
	}()

	if err := refuseBadSessionFD(fd, tmpBase); err != nil {
		return err
	}
	if err := unix.Fchmod(fd, 0o600); err != nil {
		return pathRefuse(RefuseFileMode, err.Error())
	}
	if err := refuseSessionFDMode0600(fd); err != nil {
		return err
	}
	for off := 0; off < len(data); {
		n, err := unix.Write(fd, data[off:])
		if err != nil {
			return err
		}
		if n <= 0 {
			return pathRefuse(RefuseUnsafePath, "short write to session temp")
		}
		off += n
	}
	if err := unix.Fsync(fd); err != nil {
		return err
	}
	// Temp dirent Must still name the inode we wrote (Deny rename of a replaced tmp).
	if err := refuseDirentMatchesFD(s.dirfd, tmpBase, fd); err != nil {
		return err
	}

	if err := s.refuseDestReadyForRename(exists, &st); err != nil {
		return err
	}
	// Re-bind temp immediately before commit (check≠use with dest revalidation).
	if err := refuseDirentMatchesFD(s.dirfd, tmpBase, fd); err != nil {
		return err
	}

	if !exists {
		if err := commitSessionRename(s.dirfd, tmpBase, s.base, true); err != nil {
			if errors.Is(err, unix.EEXIST) {
				return pathRefuse(RefuseCorrupt, "session create raced before rename; Deny silent overwrite")
			}
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
		tmpLive = false
	} else {
		// Atomic swap + verify the displaced dest is still the inspected inode.
		// Mismatch → mandatory rollback (fail-closed) then refuse.
		if err := commitSessionSwap(s.dirfd, tmpBase, s.base); err != nil {
			return pathRefuse(RefuseUnsafePath, err.Error())
		}
		var displaced unix.Stat_t
		derr := unix.Fstatat(s.dirfd, tmpBase, &displaced, unix.AT_SYMLINK_NOFOLLOW)
		if derr != nil || displaced.Dev != st.Dev || displaced.Ino != st.Ino {
			err := s.failClosedSwapAbort(tmpBase, fd, &st, derr)
			tmpLive = false // abort owns tmp cleanup only for fd-named dirents
			return err
		}
		// Revalidate type/nlink/mode on displaced (Deny hardlink race after pre-check).
		if err := refuseBadStat(&displaced, tmpBase); err != nil {
			tmpLive = false
			_ = s.failClosedSwapAbort(tmpBase, fd, &st, nil)
			return err
		}
		if err := refuseSessionFileMode0600(&displaced); err != nil {
			tmpLive = false
			_ = s.failClosedSwapAbort(tmpBase, fd, &st, nil)
			return err
		}
		// Verify commit bind; keep displaced prior intact under tmp (no destroy).
		if err := s.retireDisplacedSession(tmpBase, &st, fd); err != nil {
			tmpLive = false
			if rerr := s.restoreDisplacedPre(tmpBase, &st); rerr != nil {
				_ = s.ensureDetectableCorruptBasename()
				return pathRefuse(RefuseCorrupt, "session basename lost after swap; prior restore failed")
			}
			return pathRefuse(RefuseCorrupt, "session basename lost after swap; prior session restored")
		}
		// Prior may remain as tmp leak; basename holds the committed inode.
		tmpLive = false
	}

	// Basename Must name the inode we just wrote (whole-op identity).
	// tmp replaced before commit → foreign may sit at base: poison owned /
	// neutralize foreign / detectably corrupt if absent — Deny silent reuse.
	if err := refuseDirentMatchesFD(s.dirfd, s.base, fd); err != nil {
		_ = s.poisonSessionBasename(fd)
		_ = s.neutralizeForeignBasename(fd)
		_ = s.ensureDetectableCorruptBasename()
		unlinkOwnedTemp(s.dirfd, tmpBase, fd)
		tmpLive = false
		return err
	}
	return nil
}

// EnsureMode0600At verifies mode 0600 via openat on the held dirfd.
// Existing unsafe mode → refuse (Deny silent Fchmod heal of unsafe path).
func (s *BoundStorage) EnsureMode0600At() error {
	exists, st, err := s.refuseExistingSessionAt()
	if err != nil {
		return err
	}
	if !exists {
		return pathRefuse(RefuseUnsafePath, "session file missing")
	}
	if err := refuseSessionFileMode0600(&st); err != nil {
		return err
	}
	fd, err := unix.Openat(s.dirfd, s.base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return pathRefuse(RefuseSymlink, s.base)
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer unix.Close(fd)
	if err := refuseBadSessionFD(fd, s.base); err != nil {
		return err
	}
	if err := refuseSameFileIdentity(&st, fd); err != nil {
		return err
	}
	if err := refuseSessionFDMode0600(fd); err != nil {
		return err
	}
	return refuseDirentMatchesFD(s.dirfd, s.base, fd)
}
