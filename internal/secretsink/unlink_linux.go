//go:build linux

package secretsink

import "golang.org/x/sys/unix"

// unlinkHeldInode removes name under dirfd.
//
// Linux unlinkat(2) does **not** accept AT_EMPTY_PATH (EINVAL) — unlike linkat.
// Callers Must only use this for names created EXCL in-process while holding fd,
// and Must verify nlink drop on fd afterward (unlinkDirentBoundToFD).
// Pre-existing orphans are refused without unlink (see unlinkVerifiedOrphan).
func unlinkHeldInode(dirfd int, name string, fd int) error {
	_ = fd
	if err := unix.Unlinkat(dirfd, name, 0); err != nil {
		return refuse(CodeOrphanTmp, "temp unlink failed")
	}
	return nil
}
