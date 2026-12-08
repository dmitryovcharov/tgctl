package newbot

import (
	"context"
	"sync"
)

// LostReplyExchange models the dangerous during-send case: the external side
// effect was accepted, but the client never receives a reply (Must 4 / Must 5).
// RoundTrip records the outbound accept then returns Cause (or a stable refuse)
// — Drive Must MarkUnproven and Must not remint on resume.
type LostReplyExchange struct {
	mu       sync.Mutex
	Accepted []LostAccept
	// Cause is returned after recording accept. nil → botfather_lost_reply refuse.
	Cause error
}

// LostAccept is one recorded external accept without a client reply body.
type LostAccept struct {
	Message  string
	RandomID int64
}

// RoundTrip records external accept then fails without a reply body.
func (e *LostReplyExchange) RoundTrip(ctx context.Context, message string, randomID int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Accepted = append(e.Accepted, LostAccept{Message: message, RandomID: randomID})
	if e.Cause != nil {
		return "", e.Cause
	}
	return "", refuse("botfather_lost_reply", "external side effect accepted; client reply lost")
}
