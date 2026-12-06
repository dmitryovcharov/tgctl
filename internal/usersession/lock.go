package usersession

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// RefuseBusy is Exact envelope code when the session single-writer lock is held.
const RefuseBusy = "session_busy"

// SessionLock is an OS advisory exclusive lock for one session path.
// Prefer flock — Deny PID-file-only as the sole safety (PID reuse is not proof).
// Closing / process exit releases the lock (OS Prefer).
type SessionLock struct {
	fd   int
	name string
}

// LockFileName returns the basename of the lock file beside the session file.
func LockFileName(sessionBase string) string {
	return sessionBase + ".lock"
}

// AcquireSessionLock takes LOCK_EX|LOCK_NB on <base>.lock under AbsDir via
// openat O_NOFOLLOW. Caller Must Release (or process exit).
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

// ForceUnlockJournalLine is the Exact operator-visible journal for --force-unlock.
func ForceUnlockJournalLine(absSession string) string {
	return fmt.Sprintf("tgctl: force-unlock requested for session lock (%s)", absSession)
}

// WriteForceUnlockJournal emits the Explicit force-unlock journal line.
func WriteForceUnlockJournal(w io.Writer, absSession string) {
	if w == nil {
		w = os.Stderr
	}
	_, _ = fmt.Fprintln(w, ForceUnlockJournalLine(absSession))
}
