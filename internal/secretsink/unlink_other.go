//go:build unix && !linux

package secretsink

import "golang.org/x/sys/unix"

// unlinkHeldInode removes name under dirfd (pathname). Same contract as linux:
// only for in-process EXCL temps with post-unlink nlink verification.
// Pre-existing orphans are refused without unlink.
func unlinkHeldInode(dirfd int, name string, fd int) error {
	_ = fd
	if err := unix.Unlinkat(dirfd, name, 0); err != nil {
		return refuse(CodeOrphanTmp, "temp unlink failed")
	}
	return nil
}
