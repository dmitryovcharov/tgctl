//go:build windows

package usersession_test

import (
	"context"
	"path/filepath"
	"testing"

	"tgctl/internal/usersession"
)

// Windows session seams Must Explicit-refuse — Deny silent no-op / weak fallback.
func TestWindowsSessionExplicitRefuse(t *testing.T) {
	r, err := usersession.Resolve(filepath.Join(`C:\tgctl-windows-session`, "sess.json"))
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	cases := []struct {
		name string
		call func() error
	}{
		{"OpenBoundStorage", func() error {
			_, err := usersession.OpenBoundStorage(r)
			return err
		}},
		{"AcquireSessionLock", func() error {
			_, err := usersession.AcquireSessionLock(r)
			return err
		}},
		{"Prepare", func() error {
			_, err := usersession.Prepare(context.Background(), r)
			return err
		}},
		{"Inspect", func() error {
			_, err := usersession.Inspect(context.Background(), r)
			return err
		}},
		{"EnsureFileMode0600", func() error {
			return usersession.EnsureFileMode0600(r.AbsFile)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatalf("%s: want Explicit refuse, got nil", tc.name)
			}
			if got := usersession.CodeOf(err); got != usersession.RefuseUnsupportedWindows {
				t.Fatalf("%s: code=%q want %q (%v)", tc.name, got, usersession.RefuseUnsupportedWindows, err)
			}
		})
	}
}
