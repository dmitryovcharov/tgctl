package usersession

import (
	"fmt"
	"io"
	"os"
)

// RefuseBusy is Exact envelope code when the session single-writer lock is held.
const RefuseBusy = "session_busy"

// SessionLock is an OS advisory exclusive lock for one session path.
// On unix: flock fd. On windows: AcquireSessionLock refuses (no Equivalent).
type SessionLock struct {
	fd   int
	name string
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
