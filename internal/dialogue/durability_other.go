//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd

package dialogue

import "os"

func syncFile(f *os.File) error {
	return f.Sync()
}

func syncDir(path string) error {
	// No durable dir fsync guarantee — Open/Advance refuse via durabilitySupported.
	_ = path
	return nil
}

func durabilitySupported() bool { return false }
