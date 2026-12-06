//go:build darwin

package usersession

import "golang.org/x/sys/unix"

const ioctlReadTermios = unix.TIOCGETA
