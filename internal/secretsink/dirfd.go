//go:build unix

package secretsink

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// openDirNoFollowWalk opens absDir by walking each path component with
// openat(..., O_NOFOLLOW|O_DIRECTORY). Any symlink component → CodePathSymlink.
func openDirNoFollowWalk(absDir string) (int, error) {
	if err := refuseDotDotComponents(absDir); err != nil {
		return -1, err
	}
	absDir = filepath.Clean(absDir)
	if !filepath.IsAbs(absDir) {
		return -1, refuse(CodePathUnsafe, "sink parent must be absolute")
	}
	if absDir == string(filepath.Separator) {
		return -1, refuse(CodePathUnsafe, "sink at filesystem root")
	}

	dirfd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, refuse(CodePathUnsafe, "open root failed")
	}

	parts := strings.Split(absDir, string(filepath.Separator))
	built := string(filepath.Separator)
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			_ = unix.Close(dirfd)
			return -1, refuse(CodePathUnsafe, "sink path must not contain .. components")
		}
		built = filepath.Join(built, part)
		nfd, err := unix.Openat(dirfd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		_ = unix.Close(dirfd)
		if err != nil {
			if errors.Is(err, unix.ELOOP) {
				return -1, refuse(CodePathSymlink, "symlink in sink parent path")
			}
			if fi, lerr := os.Lstat(built); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
				return -1, refuse(CodePathSymlink, "symlink in sink parent path")
			}
			return -1, refuse(CodePathUnsafe, "cannot open sink parent")
		}
		dirfd = nfd
	}
	return dirfd, nil
}

func fsyncDir(dirfd int) error {
	return unix.Fsync(dirfd)
}
