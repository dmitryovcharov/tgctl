//go:build unix

package usersession

import (
	"os"

	"golang.org/x/sys/unix"
)

// StdinIsTTY reports whether os.Stdin is an interactive terminal.
func StdinIsTTY() bool {
	return fdIsTTY(int(os.Stdin.Fd()))
}

func fdIsTTY(fd int) bool {
	_, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	return err == nil
}
