//go:build darwin

package usersession

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// commitSessionRename installs tmp→base on dirfd.
// expectAbsent → RENAME_EXCL (Deny replace of a raced-in dirent).
// !expectAbsent is refused: plain Renameat cannot preserve destination identity
// (use commitSessionSwap for existing sessions).
func commitSessionRename(dirfd int, tmpBase, base string, expectAbsent bool) error {
	if !expectAbsent {
		return fmt.Errorf("session replace rename unsupported; destination identity cannot be preserved (use swap)")
	}
	return unix.RenameatxNp(dirfd, tmpBase, dirfd, base, unix.RENAME_EXCL)
}

// commitSessionSwap exchanges tmpBase and base dirents (RENAME_SWAP).
func commitSessionSwap(dirfd int, tmpBase, base string) error {
	return unix.RenameatxNp(dirfd, tmpBase, dirfd, base, unix.RENAME_SWAP)
}
