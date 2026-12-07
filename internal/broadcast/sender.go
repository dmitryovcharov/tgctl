package broadcast

import "sync/atomic"

// SenderCallCount increments when a live Bot API send would run.
// Dry-run Must leave this at zero (Must 3).
var SenderCallCount atomic.Uint64

// ResetSenderCallCount clears the dry-run mutate probe (tests).
func ResetSenderCallCount() { SenderCallCount.Store(0) }

// NoteLiveSendAttempt records that live send path was entered.
// Slice 1 refuses live as not-implemented after validation — still counts
// so dry-run tests can prove zero Bot API attempts.
func NoteLiveSendAttempt() {
	SenderCallCount.Add(1)
}
