//go:build linux

package usersession

import "golang.org/x/sys/unix"

const ioctlReadTermios = unix.TCGETS
