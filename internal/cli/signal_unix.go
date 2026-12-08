//go:build unix

package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// SupportedGracefulSignals lists unix graceful cancels Proven separately.
// Production NotifyGracefulAll listens for both; fixtures Must prove each alone.
var SupportedGracefulSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM}

// UnsupportedGracefulSignals documents signals not handled as graceful cancel.
var UnsupportedGracefulSignals []os.Signal // none on unix for this Close scope

// NotifyGraceful derives a child context canceled when sig is received.
// Each supported signal Must be Proven separately in fixtures (Deny one-signal-for-both).
func NotifyGraceful(parent context.Context, sig os.Signal) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, sig)
}

// NotifyGracefulAll listens for every SupportedGracefulSignals entry.
func NotifyGracefulAll(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, SupportedGracefulSignals...)
}
