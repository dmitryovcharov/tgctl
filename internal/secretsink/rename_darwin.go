//go:build darwin

package secretsink

import "golang.org/x/sys/unix"

// commitNoReplaceRename installs tmp→base on dirfd with RENAME_EXCL
// (Deny replace of a raced-in dirent).
func commitNoReplaceRename(dirfd int, tmpBase, base string) error {
	return unix.RenameatxNp(dirfd, tmpBase, dirfd, base, unix.RENAME_EXCL)
}

func platformSupportsAtomicNoReplace() bool { return true }
