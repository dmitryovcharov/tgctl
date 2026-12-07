//go:build windows

package secretsink_test

import (
	"path/filepath"
	"testing"

	"tgctl/internal/secretsink"
)

func TestWindowsFileSinkExplicitRefuse(t *testing.T) {
	s := &secretsink.FileSink{Path: filepath.Join(`C:\tgctl-windows-sink`, "token.json")}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodePlatformUnsupported {
		t.Fatalf("got %v want %s", err, secretsink.CodePlatformUnsupported)
	}
}
