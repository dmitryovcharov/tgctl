//go:build windows

package cli

import (
	"context"
	"os"
	"os/signal"
)

// SupportedGracefulSignals — Windows console cancel maps to os.Interrupt.
// SIGTERM is **not** claimed as Equivalent on Windows in this Close scope.
var SupportedGracefulSignals = []os.Signal{os.Interrupt}

// UnsupportedGracefulSignals — Explicit Deny advertising SIGTERM parity from unix.
var UnsupportedGracefulSignals = []os.Signal{} // documented in operational-reliability.md

// NotifyGraceful derives a child context canceled when sig is received.
func NotifyGraceful(parent context.Context, sig os.Signal) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, sig)
}

// NotifyGracefulAll listens for every SupportedGracefulSignals entry.
func NotifyGracefulAll(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, SupportedGracefulSignals...)
}
