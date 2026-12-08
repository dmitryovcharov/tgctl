package usersession

import (
	"fmt"
	"io"
	"os"
	"sync"
)

// RefuseBusy is Exact envelope code when the session single-writer lock is held.
const RefuseBusy = "session_busy"

// RefuseLockCanceled is Exact envelope code when lock wait is canceled via ctx
// before the lock is acquired / before the guarded fn starts
// (feature:operational-reliability Must 6).
const RefuseLockCanceled = "session_lock_canceled"

// SessionLock is an OS advisory exclusive lock for one session path.
// On unix: flock fd. On windows: exclusive open handle (share mode 0).
type SessionLock struct {
	fd          int
	name        string
	mu          sync.Mutex
	stopCtx     func() bool // unused for wait binding; reserved for Release sync
	releaseOnce sync.Once
}

// Release drops the lock. Idempotent under concurrent release paths.
func (l *SessionLock) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	stop := l.stopCtx
	l.stopCtx = nil
	l.mu.Unlock()
	if stop != nil {
		stop()
	}
	var err error
	l.releaseOnce.Do(func() {
		err = l.platformRelease()
	})
	return err
}

func (l *SessionLock) releaseFromContext() {
	l.mu.Lock()
	l.stopCtx = nil
	l.mu.Unlock()
	l.releaseOnce.Do(func() {
		_ = l.platformRelease()
	})
}

// LockFileName returns the basename of the lock file beside the session file.
func LockFileName(sessionBase string) string {
	return sessionBase + ".lock"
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
