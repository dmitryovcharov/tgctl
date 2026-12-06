package usersession_test

import (
	"os"
	"path/filepath"
	"testing"
)

// localTemp creates a temp dir under the module CWD so the absolute path does
// not traverse macOS /var→/private/var (openat O_NOFOLLOW walk would refuse).
func localTemp(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", "sess-test-")
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(abs) })
	return abs
}
