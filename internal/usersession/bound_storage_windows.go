//go:build windows

package usersession

import "context"

// BoundStorage exists for API symmetry with unix. OpenBoundStorage never returns
// a usable instance on windows — Deny claiming openat/O_NOFOLLOW semantics.
type BoundStorage struct{}

// OpenBoundStorage Explicit-refuses on windows (no Equivalent openat/O_NOFOLLOW).
func OpenBoundStorage(r Resolved) (*BoundStorage, error) {
	_ = r
	return nil, pathRefuse(RefuseUnsupportedWindows, "bound session storage unsupported on windows (no openat/O_NOFOLLOW Equivalent)")
}

func (s *BoundStorage) Close() error { return nil }

func (s *BoundStorage) LoadSession(context.Context) ([]byte, error) {
	return nil, pathRefuse(RefuseUnsupportedWindows, "bound session storage unsupported on windows")
}

func (s *BoundStorage) StoreSession(context.Context, []byte) error {
	return pathRefuse(RefuseUnsupportedWindows, "bound session storage unsupported on windows")
}

func (s *BoundStorage) EnsureMode0600At() error {
	return pathRefuse(RefuseUnsupportedWindows, "bound session storage unsupported on windows")
}
