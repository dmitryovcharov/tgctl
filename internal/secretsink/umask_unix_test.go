//go:build unix

package secretsink_test

import "golang.org/x/sys/unix"

func unixUmask(mask int) int {
	return unix.Umask(mask)
}
