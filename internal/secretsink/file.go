package secretsink

import (
	"crypto/rand"
	"encoding/hex"
	"errors"

	"golang.org/x/sys/unix"
)

// FileSink publishes Result to a file: dest via dirfd + atomic no-replace.
// Implements dialogue.Sink.
type FileSink struct {
	Path string
}

// Deliver publishes or idempotently completes when dest Exact-matches expected.
func (f *FileSink) Deliver(operationID, username, token string) error {
	want, err := NewResult(operationID, username, token)
	if err != nil {
		return err
	}
	resolved, err := ResolvePath(f.Path)
	if err != nil {
		return err
	}
	if !platformSupportsAtomicNoReplace() {
		return refuse(CodePlatformUnsupported, "file sink requires darwin/linux atomic no-replace + dirfd")
	}
	dirfd, err := openDirNoFollowWalk(resolved.AbsParent)
	if err != nil {
		return err
	}
	defer unix.Close(dirfd)

	// Orphan policy before publish/complete (Must): TempPrefix dirents only,
	// after proving they are not the published result — else refuse.
	if err := reconcilePrefixedOrphans(dirfd, resolved.Base); err != nil {
		return err
	}

	// Recheck worktree after dirfd open (Deny .git created between ResolvePath
	// and publish). Final recheck after success closes the mid-flight window.
	if err := refuseWorktree(resolved.AbsFile); err != nil {
		return err
	}

	exists, err := inspectDest(dirfd, resolved.Base)
	if err != nil {
		return err
	}
	var pubErr error
	if exists {
		pubErr = completeIfMatch(dirfd, resolved.Base, want)
	} else {
		pubErr = publishAbsent(dirfd, resolved.Base, resolved.AbsFile, want)
	}
	if pubErr != nil {
		return pubErr
	}
	if err := refuseWorktree(resolved.AbsFile); err != nil {
		// Fresh publish must not leave the secret in a worktree when Deny hits
		// only after rename (Must: worktree path → Deny in v1).
		if !exists {
			_ = rollbackPublishedIfMatch(dirfd, resolved.Base, want)
		}
		return err
	}
	return nil
}

func inspectDest(dirfd int, base string) (exists bool, err error) {
	var st unix.Stat_t
	err = unix.Fstatat(dirfd, base, &st, unix.AT_SYMLINK_NOFOLLOW)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return false, nil
		}
		return false, refuse(CodePathUnsafe, "fstatat dest failed")
	}
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return true, refuse(CodePathSymlink, "sink dest is a symlink")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return true, refuse(CodePathUnsafe, "sink dest is not a regular file")
	}
	return true, nil
}

// completeIfMatch opens the dest once: read+Exact-match+fsync on that same FD
// (Deny reopen basename for durableConfirm — replacement would fsync a foreign inode).
func completeIfMatch(dirfd int, base string, want Result) error {
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, base, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return refuse(CodePathUnsafe, "fstatat before complete failed")
	}
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return refuse(CodePathSymlink, "sink dest is a symlink")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return refuse(CodePathUnsafe, "sink dest is not a regular file")
	}
	fd, err := unix.Openat(dirfd, base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return refuse(CodePathSymlink, "sink dest open hit symlink")
		}
		return refuse(CodePathUnsafe, "open sink dest failed")
	}
	defer unix.Close(fd)
	var ost unix.Stat_t
	if err := unix.Fstat(fd, &ost); err != nil {
		return refuse(CodePathUnsafe, "fstat sink dest failed")
	}
	if ost.Dev != st.Dev || ost.Ino != st.Ino {
		return refuse(CodePathUnsafe, "sink dest identity changed between check and open")
	}
	raw, mode, err := readAllExact(fd, &ost)
	if err != nil {
		return err
	}
	if mode&0o7777 != 0o600 {
		return refuse(CodeFileMode, "existing sink file mode must be Exact 0600")
	}
	got, err := ParseResult(raw)
	if err != nil {
		return err
	}
	if !got.Equal(want) {
		return refuse(CodeResultMismatch, "existing sink result does not Exact-match expected")
	}
	// fsync the same FD whose content matched (Must file+dir durability).
	if err := unix.Fsync(fd); err != nil {
		return refuse(CodeWriteFailed, "fsync existing sink file failed")
	}
	if err := refuseDirentMatchesFD(dirfd, base, fd); err != nil {
		return err
	}
	if err := fsyncDir(dirfd); err != nil {
		return refuse(CodeWriteFailed, "fsync sink dir failed")
	}
	return nil
}

func readRegularNoFollow(dirfd int, base string) ([]byte, uint32, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(dirfd, base, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, 0, refuse(CodePathUnsafe, "fstatat before read failed")
	}
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return nil, 0, refuse(CodePathSymlink, "sink dest is a symlink")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, 0, refuse(CodePathUnsafe, "sink dest is not a regular file")
	}
	fd, err := unix.Openat(dirfd, base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, 0, refuse(CodePathSymlink, "sink dest open hit symlink")
		}
		return nil, 0, refuse(CodePathUnsafe, "open sink dest failed")
	}
	defer unix.Close(fd)
	var ost unix.Stat_t
	if err := unix.Fstat(fd, &ost); err != nil {
		return nil, 0, refuse(CodePathUnsafe, "fstat sink dest failed")
	}
	if ost.Dev != st.Dev || ost.Ino != st.Ino {
		return nil, 0, refuse(CodePathUnsafe, "sink dest identity changed between check and open")
	}
	raw, mode, err := readAllExact(fd, &ost)
	if err != nil {
		return nil, 0, err
	}
	// Re-validate basename still names the inode we read (Deny rename-detach).
	if err := refuseDirentMatchesFD(dirfd, base, fd); err != nil {
		return nil, 0, err
	}
	return raw, mode, nil
}

// readAllExact reads until EOF and refuses if size/identity drifted vs pre-stat
// (Deny accepting a matching prefix of a concurrently extended file).
func readAllExact(fd int, pre *unix.Stat_t) ([]byte, uint32, error) {
	var buf []byte
	tmp := make([]byte, 32*1024)
	for {
		n, err := unix.Read(fd, tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			return nil, 0, refuse(CodePathUnsafe, "read sink dest failed")
		}
		if n == 0 {
			break
		}
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil {
		return nil, 0, refuse(CodePathUnsafe, "fstat after read failed")
	}
	if after.Dev != pre.Dev || after.Ino != pre.Ino {
		return nil, 0, refuse(CodePathUnsafe, "sink inode changed during read")
	}
	if after.Size != int64(len(buf)) {
		return nil, 0, refuse(CodePathUnsafe, "sink size changed during read")
	}
	return buf, uint32(after.Mode), nil
}

func publishAbsent(dirfd int, base, absFile string, want Result) (retErr error) {
	payload, err := want.MarshalJSONBytes()
	if err != nil {
		return err
	}
	tmpBase, err := freshTempBase()
	if err != nil {
		return err
	}
	fd, err := unix.Openat(
		dirfd,
		tmpBase,
		unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC,
		0o600,
	)
	if err != nil {
		return refuse(CodeWriteFailed, "create sink temp failed")
	}
	cleanup := true
	defer func() {
		if cleanup {
			if uerr := unlinkOwnedTemp(dirfd, tmpBase, fd); uerr != nil {
				// Never pathname-unlink: wipe secret on the held temp inode.
				_ = wipeHeldInode(fd)
				if retErr == nil {
					retErr = uerr
				}
			}
		}
		_ = unix.Close(fd)
	}()

	if err := unix.Fchmod(fd, 0o600); err != nil {
		return refuse(CodeFileMode, "fchmod sink temp to 0600 failed")
	}
	if err := writeAllFD(fd, payload); err != nil {
		return err
	}
	if err := unix.Fsync(fd); err != nil {
		return refuse(CodeWriteFailed, "fsync sink temp failed")
	}
	// Narrow window: Deny worktree immediately before no-replace rename.
	if err := refuseWorktree(absFile); err != nil {
		return err
	}
	if err := commitNoReplaceRename(dirfd, tmpBase, base); err != nil {
		if errors.Is(err, unix.EEXIST) {
			// Race: dest appeared — try idempotent match; unlink our temp only
			// after proving dirent identity (cleanup still owns fd+name).
			if merr := completeIfMatch(dirfd, base, want); merr == nil {
				if uerr := unlinkOwnedTemp(dirfd, tmpBase, fd); uerr != nil {
					cleanup = false
					return uerr
				}
				cleanup = false
				return nil
			}
			return refuse(CodeDestExists, "sink dest appeared during publish; Deny overwrite")
		}
		return refuse(CodePlatformUnsupported, "atomic no-replace rename failed")
	}
	cleanup = false
	if err := fsyncDir(dirfd); err != nil {
		return refuse(CodeWriteFailed, "fsync sink dir failed")
	}
	raw, mode, err := readRegularNoFollow(dirfd, base)
	if err != nil {
		return err
	}
	if mode&0o7777 != 0o600 {
		return refuse(CodeFileMode, "published sink file mode must be Exact 0600")
	}
	got, err := ParseResult(raw)
	if err != nil {
		return err
	}
	if !got.Equal(want) {
		return refuse(CodeResultMismatch, "published sink content does not Exact-match")
	}
	return nil
}

func writeAllFD(fd int, payload []byte) error {
	off := 0
	for off < len(payload) {
		n, err := unix.Write(fd, payload[off:])
		if n > 0 {
			off += n
		}
		if err != nil {
			return refuse(CodeWriteFailed, "write sink temp failed")
		}
		if n == 0 {
			return refuse(CodeWriteFailed, "short write to sink temp")
		}
	}
	return nil
}

func freshTempBase() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", refuse(CodeWriteFailed, "entropy for sink temp failed")
	}
	return TempPrefix + hex.EncodeToString(b[:]), nil
}
