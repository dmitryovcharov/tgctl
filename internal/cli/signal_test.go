//go:build unix

package cli

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestNotifyGracefulSIGINTSeparate(t *testing.T) {
	// Must 3a: SIGINT Proven separately.
	ctx, stop := NotifyGraceful(context.Background(), syscall.SIGINT)
	defer stop()
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("SIGINT did not cancel context")
	}
}

func TestNotifyGracefulSIGTERMSeparate(t *testing.T) {
	// Must 3a: SIGTERM Proven separately (Deny one-signal-for-both).
	ctx, stop := NotifyGraceful(context.Background(), syscall.SIGTERM)
	defer stop()
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("SIGTERM did not cancel context")
	}
}

func TestSupportedGracefulSignalsDocumented(t *testing.T) {
	if len(SupportedGracefulSignals) < 2 {
		t.Fatalf("unix Must document SIGINT+SIGTERM separately, got %#v", SupportedGracefulSignals)
	}
}
