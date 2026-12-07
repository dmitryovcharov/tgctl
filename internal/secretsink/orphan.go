//go:build unix

package secretsink

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// refuseDirentMatchesFD ensures basename still names the inode held by fd
// (Deny unlink/read success after rename-detach of the path).
func refuseDirentMatchesFD(dirfd int, base string, fd int) error {
	var pathSt unix.Stat_t
	if err := unix.Fstatat(dirfd, base, &pathSt, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return refuse(CodePathUnsafe, "dirent fstatat failed")
	}
	var fdSt unix.Stat_t
	if err := unix.Fstat(fd, &fdSt); err != nil {
		return refuse(CodePathUnsafe, "dirent fstat fd failed")
	}
	if pathSt.Dev != fdSt.Dev || pathSt.Ino != fdSt.Ino {
		return refuse(CodePathUnsafe, "dirent no longer names held inode")
	}
	return nil
}

// wipeHeldInode destroys bytes on the open fd only (never pathname unlink).
func wipeHeldInode(fd int) error {
	if err := unix.Ftruncate(fd, 0); err != nil {
		return refuse(CodeOrphanTmp, "wipe held inode failed")
	}
	if err := unix.Fsync(fd); err != nil {
		return refuse(CodeOrphanTmp, "fsync wiped inode failed")
	}
	return nil
}

// unlinkOwnedTemp deletes the TempPrefix name only via fd-unlink when available.
func unlinkOwnedTemp(dirfd int, name string, fd int) error {
	if !strings.HasPrefix(name, TempPrefix) {
		return refuse(CodeOrphanTmp, "unlink refused: name lacks temp prefix")
	}
	return unlinkDirentBoundToFD(dirfd, name, fd)
}

// unlinkDirentBoundToFD proves name→fd then fd-unlinks. Never pathname Unlinkat.
func unlinkDirentBoundToFD(dirfd int, name string, fd int) error {
	var before unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil {
		return refuse(CodeOrphanTmp, "fstat before unlink failed")
	}
	if err := refuseDirentMatchesFD(dirfd, name, fd); err != nil {
		return refuse(CodeOrphanTmp, "dirent identity unverified; Deny unlink")
	}
	if err := unlinkHeldInode(dirfd, name, fd); err != nil {
		return err
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil {
		return refuse(CodeOrphanTmp, "fstat after unlink failed")
	}
	if after.Dev != before.Dev || after.Ino != before.Ino {
		return refuse(CodeOrphanTmp, "held inode identity changed across unlink")
	}
	if after.Nlink >= before.Nlink {
		return refuse(CodeOrphanTmp, "unlink did not drop held inode nlink")
	}
	return nil
}

// reconcilePrefixedOrphans deletes TempPrefix dirents that are proven not the
// published basename. Unprovable / unsafe-delete platforms → refuse.
func reconcilePrefixedOrphans(dirfd int, publishedBase string) error {
	names, err := listDirNames(dirfd)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !strings.HasPrefix(name, TempPrefix) {
			continue
		}
		if name == publishedBase {
			return refuse(CodeOrphanTmp, "published basename collides with temp prefix")
		}
		if err := unlinkVerifiedOrphan(dirfd, name, publishedBase); err != nil {
			return err
		}
	}
	return nil
}

func unlinkVerifiedOrphan(dirfd int, name, publishedBase string) error {
	var st unix.Stat_t
	err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	if err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return refuse(CodeOrphanTmp, "orphan fstatat failed")
	}
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return refuse(CodeOrphanTmp, "orphan temp is a symlink; Deny unlink")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return refuse(CodeOrphanTmp, "orphan temp is not a regular file; Deny unlink")
	}
	// Prove not the published result (inode compare when published exists).
	var pub unix.Stat_t
	perr := unix.Fstatat(dirfd, publishedBase, &pub, unix.AT_SYMLINK_NOFOLLOW)
	if perr == nil {
		if pub.Dev == st.Dev && pub.Ino == st.Ino {
			return refuse(CodeOrphanTmp, "temp prefix names published result inode; Deny unlink")
		}
	} else if !errors.Is(perr, unix.ENOENT) {
		return refuse(CodeOrphanTmp, "published fstatat during orphan check failed")
	}
	// Linux unlinkat does not support AT_EMPTY_PATH (EINVAL). Pathname unlink of
	// a pre-existing orphan is check≠use (can delete a raced-in published
	// result before nlink detects it). Must: else refuse — operator removes
	// TempPrefix dirents manually. In-process EXCL temps use unlinkOwnedTemp.
	_ = name
	return refuse(CodeOrphanTmp, "pre-existing temp prefix present; Deny unsafe pathname orphan unlink")
}

// rollbackPublishedIfMatch removes or wipes base only when content Exact-equals want.
func rollbackPublishedIfMatch(dirfd int, base string, want Result) error {
	fd, err := unix.Openat(dirfd, base, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		// O_RDWR needed for Ftruncate wipe fallback; retry RDONLY+unlink-only path.
		fd, err = unix.Openat(dirfd, base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != nil {
			if errors.Is(err, unix.ENOENT) {
				return nil
			}
			return refuse(CodeOrphanTmp, "rollback open failed")
		}
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return refuse(CodeOrphanTmp, "rollback fstat failed")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return refuse(CodeOrphanTmp, "rollback dest not regular; Deny unlink")
	}
	raw, _, err := readAllExact(fd, &st)
	if err != nil {
		return err
	}
	got, err := ParseResult(raw)
	if err != nil {
		return refuse(CodeOrphanTmp, "rollback content unproven; Deny unlink")
	}
	if !got.Equal(want) {
		return refuse(CodeOrphanTmp, "rollback content mismatch; Deny unlink")
	}
	if err := unlinkDirentBoundToFD(dirfd, base, fd); err != nil {
		// No pathname unlink: wipe token bytes on the held inode only.
		if werr := wipeHeldInode(fd); werr != nil {
			return werr
		}
		_ = fsyncDir(dirfd)
		return nil
	}
	_ = fsyncDir(dirfd)
	return nil
}

func listDirNames(dirfd int) ([]string, error) {
	fd, err := unix.Openat(dirfd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, refuse(CodePathUnsafe, "open dir for orphan scan failed")
	}
	f := os.NewFile(uintptr(fd), ".")
	defer f.Close()
	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, refuse(CodePathUnsafe, "readdir orphan scan failed")
	}
	return names, nil
}
