package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProcessCrashNotPowerLossInDocs(t *testing.T) {
	// Must 7: docs Explicitly scope process cancel/death vs power-loss.
	root := filepath.Join("..", "..", "docs", "operational-reliability.md")
	b, err := os.ReadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	docs := string(b)
	for _, needle := range []string{
		"SIGINT",
		"SIGTERM",
		"SIGKILL",
		"Power loss",
		"power-loss",
		"Deny",
		"accepted",
		"dialogue_unknown",
		"session_lock_canceled",
	} {
		if !strings.Contains(docs, needle) {
			t.Fatalf("docs missing %q", needle)
		}
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(docs, "Interrupt") && !strings.Contains(docs, "Windows") {
			t.Fatal("windows scope must be documented")
		}
	}
}

func TestAbruptNotInGracefulSignalList(t *testing.T) {
	// Must 3b: SIGKILL / TerminateProcess are not graceful handlers.
	for _, sig := range SupportedGracefulSignals {
		name := sig.String()
		if strings.Contains(strings.ToUpper(name), "KILL") {
			t.Fatalf("SIGKILL must not be graceful: %v", sig)
		}
	}
}
