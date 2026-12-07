package usersession_test

import (
	"testing"

	"tgctl/internal/usersession"
)

func TestWindowsFSDispositionAcceptNTFS(t *testing.T) {
	code, msg, uns := usersession.WindowsFSDisposition("", "NTFS")
	if uns || code != "" || msg != "" {
		t.Fatalf("NTFS accept got unsupported=%v code=%q msg=%q", uns, code, msg)
	}
}

func TestWindowsFSDispositionRefuseUnsupportedDouble(t *testing.T) {
	code, msg, uns := usersession.WindowsFSDisposition("unsupported", "NTFS")
	if !uns || code != usersession.RefuseUnsupportedFS {
		t.Fatalf("double refuse got unsupported=%v code=%q msg=%q", uns, code, msg)
	}
}

func TestWindowsFSDispositionRefuseNonNTFS(t *testing.T) {
	code, msg, uns := usersession.WindowsFSDisposition("", "exFAT")
	if !uns || code != usersession.RefuseUnsupportedFS {
		t.Fatalf("exFAT refuse got unsupported=%v code=%q msg=%q", uns, code, msg)
	}
	if msg == "" {
		t.Fatal("expected reason for non-NTFS")
	}
}
