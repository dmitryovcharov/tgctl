//go:build unix

package secretsink

// UnlinkOwnedTempForTest exports unlinkOwnedTemp for identity-guard tests.
func UnlinkOwnedTempForTest(dirfd int, name string, fd int) error {
	return unlinkOwnedTemp(dirfd, name, fd)
}

// RollbackPublishedIfMatchForTest exports rollback for worktree-undo tests.
func RollbackPublishedIfMatchForTest(dirfd int, base string, want Result) error {
	return rollbackPublishedIfMatch(dirfd, base, want)
}
