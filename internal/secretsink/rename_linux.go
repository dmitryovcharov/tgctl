//go:build linux

package secretsink

import "golang.org/x/sys/unix"

// commitNoReplaceRename installs tmp→base on dirfd with RENAME_NOREPLACE
// (Deny replace of a raced-in dirent).
func commitNoReplaceRename(dirfd int, tmpBase, base string) error {
	return unix.Renameat2(dirfd, tmpBase, dirfd, base, unix.RENAME_NOREPLACE)
}

func platformSupportsAtomicNoReplace() bool { return true }
