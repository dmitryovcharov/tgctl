//go:build windows

package usersession

// AcquireSessionLock Explicit-refuses on windows — Deny silent no-op or
// pathname lock files without flock Equivalent.
func AcquireSessionLock(r Resolved) (*SessionLock, error) {
	_ = r
	return nil, pathRefuse(RefuseUnsupportedWindows, "session flock unsupported on windows")
}

// Release is a no-op for a never-acquired windows lock handle.
func (l *SessionLock) Release() error {
	if l == nil {
		return nil
	}
	l.fd = -1
	return nil
}
