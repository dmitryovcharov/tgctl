//go:build windows

package usersession

import "context"

// Inspect Explicit-refuses on windows — Deny appearing to classify sessions
// without unix openat/no-follow guarantees.
func Inspect(ctx context.Context, r Resolved) (SessionClass, error) {
	_, _ = ctx, r
	return SessionAbsent, pathRefuse(RefuseUnsupportedWindows, "session inspect unsupported on windows (no openat/O_NOFOLLOW Equivalent)")
}

// Prepare Explicit-refuses on windows — Deny mkdir/pathname fallbacks that look
// like success without the unix session contract.
func Prepare(ctx context.Context, r Resolved) (SessionClass, error) {
	_, _ = ctx, r
	return SessionAbsent, pathRefuse(RefuseUnsupportedWindows, "session prepare unsupported on windows (no openat/O_NOFOLLOW Equivalent)")
}

// EnsureFileMode0600 Explicit-refuses on windows — Deny weaker os.Chmod fallback.
func EnsureFileMode0600(path string) error {
	_ = path
	return pathRefuse(RefuseUnsupportedWindows, "session chmod-via-dirfd unsupported on windows")
}
