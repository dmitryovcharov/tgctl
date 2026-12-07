//go:build windows

package usersession

// StdinIsTTY reports interactive stdin. Windows has no unix termios path here;
// session login still refuses via Prepare/OpenBoundStorage — Deny fake TTY success.
func StdinIsTTY() bool {
	return false
}
