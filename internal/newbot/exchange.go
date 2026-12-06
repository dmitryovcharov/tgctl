package newbot

import (
	"context"
	"sync"
)

// Exchange sends one BotFather-bound message and returns the next reply text.
// randomID Must be the Exact durable SendIntent.RandomID for unresolved sends
// (Deny reminting on resume). Production uses gotd; tests inject ScriptedExchange.
type Exchange interface {
	RoundTrip(ctx context.Context, message string, randomID int64) (reply string, err error)
}

// ScriptedExchange returns replies in order for each RoundTrip (test / harness).
type ScriptedExchange struct {
	mu        sync.Mutex
	Replies   []string
	Sent      []string
	RandomIDs []int64
}

// RoundTrip records the outbound message + randomID and pops the next scripted reply.
func (s *ScriptedExchange) RoundTrip(ctx context.Context, message string, randomID int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Sent = append(s.Sent, message)
	s.RandomIDs = append(s.RandomIDs, randomID)
	if len(s.Replies) == 0 {
		return "", refuse("botfather_unexpected", "scripted exchange exhausted (no reply)")
	}
	r := s.Replies[0]
	s.Replies = s.Replies[1:]
	return r, nil
}
