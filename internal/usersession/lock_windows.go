//go:build windows

package usersession

import (
	"golang.org/x/sys/windows"
)

// AcquireSessionLock takes an exclusive open on sessionBase.lock relative to a
// held directory handle (share mode 0). Handle lifetime ≡ lock lifetime.
func AcquireSessionLock(r Resolved) (*SessionLock, error) {
	dir, err := openDirRelativeWalk(r.AbsDir)
	if err != nil {
		if CodeOf(err) != "" {
			return nil, err
		}
		if isNotFoundNT(err) {
			return nil, pathRefuse(RefuseUnsafePath, "session dir missing for lock")
		}
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer windows.CloseHandle(dir)
	if err := refuseNTFSHandle(dir); err != nil {
		return nil, err
	}

	name := LockFileName(r.Base)
	h, err := openRelativeFile(dir, name, true, true)
	if err != nil {
		if CodeOf(err) != "" {
			return nil, err
		}
		return nil, pathRefuse(RefuseUnsafePath, err.Error())
	}
	return &SessionLock{fd: int(h), name: name}, nil
}

// Release closes the exclusive lock handle (owner-process exit also releases).
func (l *SessionLock) Release() error {
	if l == nil || l.fd < 0 {
		return nil
	}
	err := windows.CloseHandle(windows.Handle(l.fd))
	l.fd = -1
	return err
}
