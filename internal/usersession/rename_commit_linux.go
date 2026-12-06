//go:build linux

package usersession

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// commitSessionRename installs tmp→base on dirfd.
// expectAbsent → RENAME_NOREPLACE (Deny replace of a raced-in dirent).
// !expectAbsent is refused: plain Renameat cannot preserve destination identity
// (use commitSessionSwap for existing sessions).
func commitSessionRename(dirfd int, tmpBase, base string, expectAbsent bool) error {
	if !expectAbsent {
		return fmt.Errorf("session replace rename unsupported; destination identity cannot be preserved (use swap)")
	}
	return unix.Renameat2(dirfd, tmpBase, dirfd, base, unix.RENAME_NOREPLACE)
}

// commitSessionSwap exchanges tmpBase and base dirents (RENAME_EXCHANGE).
func commitSessionSwap(dirfd int, tmpBase, base string) error {
	return unix.Renameat2(dirfd, tmpBase, dirfd, base, unix.RENAME_EXCHANGE)
}
