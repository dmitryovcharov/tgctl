//go:build unix

package usersession

import (
	"errors"

	"golang.org/x/sys/unix"
)

func AcquireSessionLock(r Resolved) (*SessionLock, error) {
	dirfd, err := openDirNoFollowWalk(r.AbsDir)
	if err != nil {
		return nil, err
	}
	defer unix.Close(dirfd)

	name := LockFileName(r.Base)
	fd, err := unix.Openat(
		dirfd,
		name,
		unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC,
		0o600,
	)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, pathRefuse(RefuseSymlink, name)
		}
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return nil, pathRefuse(RefuseBusy, "session lock held by another process")
		}
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	return &SessionLock{fd: fd, name: name}, nil
}

// Release drops the flock and closes the fd.
func (l *SessionLock) Release() error {
	if l == nil || l.fd < 0 {
		return nil
	}
	_ = unix.Flock(l.fd, unix.LOCK_UN)
	err := unix.Close(l.fd)
	l.fd = -1
	return err
}
