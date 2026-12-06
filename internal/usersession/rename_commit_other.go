//go:build !darwin && !linux

package usersession

import "fmt"

// commitSessionRename refuses on this platform: plain Renameat cannot preserve
// destination identity (silently replaces a raced symlink/hardlink/foreign
// dirent). Atomic no-replace / swap exist only on darwin/linux — Refuse rather
// than check-then-rename.
func commitSessionRename(dirfd int, tmpBase, base string, expectAbsent bool) error {
	_, _, _, _ = dirfd, tmpBase, base, expectAbsent
	if expectAbsent {
		return fmt.Errorf("session atomic no-replace rename unsupported on this platform")
	}
	return fmt.Errorf("session replace rename unsupported on this platform; destination identity cannot be preserved")
}

func commitSessionSwap(dirfd int, tmpBase, base string) error {
	_, _, _ = dirfd, tmpBase, base
	return fmt.Errorf("session rename swap unsupported on this platform")
}
