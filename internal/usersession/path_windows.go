//go:build windows

package usersession

import (
	"context"
	"errors"

	"github.com/gotd/td/session"
	"golang.org/x/sys/windows"
)

// Inspect classifies an existing session using a handle-relative directory walk.
func Inspect(ctx context.Context, r Resolved) (SessionClass, error) {
	dir, err := openDirRelativeWalk(r.AbsDir)
	if err != nil {
		if isNotFoundNT(err) {
			return SessionAbsent, nil
		}
		if CodeOf(err) != "" {
			return SessionAbsent, err
		}
		return SessionAbsent, pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer windows.CloseHandle(dir)
	if err := refuseNTFSHandle(dir); err != nil {
		return SessionAbsent, err
	}
	return classifyFileWindows(ctx, dir, r.Base)
}

// Prepare creates/validates the session directory (user-only ACL, no reparse)
// and classifies an existing session file via held directory handle.
func Prepare(ctx context.Context, r Resolved) (SessionClass, error) {
	dir, err := ensureDirRelativeWalk(r.AbsDir)
	if err != nil {
		return SessionAbsent, err
	}
	defer windows.CloseHandle(dir)
	if err := refuseNTFSHandle(dir); err != nil {
		return SessionAbsent, err
	}
	return classifyFileWindows(ctx, dir, r.Base)
}

func classifyFileWindows(ctx context.Context, dir windows.Handle, base string) (SessionClass, error) {
	storage := &BoundStorage{dir: dir, base: base, owned: false}
	loader := session.Loader{Storage: storage}
	data, err := loader.Load(ctx)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return SessionAbsent, nil
		}
		if CodeOf(err) != "" {
			return SessionAbsent, err
		}
		raw, rerr := storage.LoadSession(ctx)
		if rerr == nil && len(raw) == 0 {
			return SessionCorrupt, pathRefuse(RefuseCorrupt, "existing session empty or ambiguous; Deny silent re-login")
		}
		if CodeOf(rerr) == RefuseReparse || CodeOf(rerr) == RefuseUnsafePath {
			return SessionAbsent, rerr
		}
		return SessionCorrupt, pathRefuse(RefuseCorrupt, "session unreadable or ambiguous")
	}
	if data == nil {
		return SessionAbsent, nil
	}
	return SessionValid, nil
}

// EnsureFileMode0600 applies user-only ACL on the session file via a relative open
// from a held parent directory handle.
func EnsureFileMode0600(path string) error {
	r, err := Resolve(path)
	if err != nil {
		return err
	}
	dir, err := openDirRelativeWalk(r.AbsDir)
	if err != nil {
		if CodeOf(err) != "" {
			return err
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer windows.CloseHandle(dir)
	if err := refuseNTFSHandle(dir); err != nil {
		return err
	}
	h, err := openRelativeFile(dir, r.Base, false, false)
	if err != nil {
		if CodeOf(err) != "" {
			return err
		}
		return pathRefuse(RefuseUnsafePath, err.Error())
	}
	defer windows.CloseHandle(h)
	if err := refuseNonUserACL(h); err != nil {
		return err
	}
	return applyUserOnlyACL(h)
}
