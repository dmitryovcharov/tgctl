package secretsink_test

import (
	"testing"

	"tgctl/internal/secretsink"
)

func TestWindowsFSDispositionAcceptNTFS(t *testing.T) {
	code, msg, uns := secretsink.WindowsFSDisposition("", "NTFS")
	if uns || code != "" || msg != "" {
		t.Fatalf("NTFS accept got unsupported=%v code=%q msg=%q", uns, code, msg)
	}
	code, msg, uns = secretsink.WindowsFSDisposition("other", "NTFS")
	if uns || code != "" {
		t.Fatalf("non-forcing double still accept: unsupported=%v code=%q msg=%q", uns, code, msg)
	}
}

func TestWindowsFSDispositionRefuseUnsupportedDouble(t *testing.T) {
	code, msg, uns := secretsink.WindowsFSDisposition("unsupported", "NTFS")
	if !uns || code != secretsink.CodePlatformUnsupported {
		t.Fatalf("double refuse got unsupported=%v code=%q msg=%q", uns, code, msg)
	}
}

func TestWindowsFSDispositionRefuseNonNTFS(t *testing.T) {
	code, msg, uns := secretsink.WindowsFSDisposition("", "FAT32")
	if !uns || code != secretsink.CodePlatformUnsupported {
		t.Fatalf("FAT32 refuse got unsupported=%v code=%q msg=%q", uns, code, msg)
	}
	if msg == "" {
		t.Fatal("expected reason for non-NTFS")
	}
}
