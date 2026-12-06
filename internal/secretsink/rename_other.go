//go:build !darwin && !linux

package secretsink

import "fmt"

func commitNoReplaceRename(dirfd int, tmpBase, base string) error {
	_, _, _ = dirfd, tmpBase, base
	return fmt.Errorf("atomic no-replace rename unsupported on this platform")
}

func platformSupportsAtomicNoReplace() bool { return false }
