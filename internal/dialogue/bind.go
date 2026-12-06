package dialogue

import "strings"

// BindKey is the Telegram bind identity (peer + message) — Deny text-only.
type BindKey struct {
	PeerID    int64
	MessageID int
}

// BindAttempt is one candidate reply binding for an operation.
type BindAttempt struct {
	Key      BindKey
	TextOnly bool
}

// ResolveBind returns ok when Exactly one peer+message bind matches.
// Text-only or non-unique → dialogue_unknown.
func ResolveBind(attempts []BindAttempt) (BindKey, error) {
	var hits []BindKey
	for _, a := range attempts {
		if a.TextOnly || a.Key.PeerID == 0 || a.Key.MessageID == 0 {
			return BindKey{}, refuse(CodeDialogueUnknown, "text-only or incomplete bind denied")
		}
		hits = append(hits, a.Key)
	}
	if len(hits) != 1 {
		return BindKey{}, refuse(CodeDialogueUnknown, "bind not unique")
	}
	return hits[0], nil
}

// Sink is the delivery interface owned here; bytes/modes land in sink feature.
type Sink interface {
	Deliver(operationID, username, token string) error
}

// PendingResult is the durable mint success payload before publish.
type PendingResult struct {
	OperationID string
	Username    string
	Token       string
}

// DeliverAfterPending publishes via Sink only when tip is durable pending_result.
// On sink success, advances to completed.
func (j *Journal) DeliverAfterPending(sink Sink, pr PendingResult) error {
	if j.tip.State != StatePendingResult {
		return refuse(CodePendingRequired, "pending_result must be durable before publish")
	}
	if strings.TrimSpace(pr.OperationID) == "" || pr.OperationID != j.tip.OperationID {
		return refuse(CodeUnfinished, "pending result operation_id mismatch")
	}
	if sink == nil {
		return refuse(CodePendingRequired, "sink required")
	}
	if err := sink.Deliver(pr.OperationID, pr.Username, pr.Token); err != nil {
		return err
	}
	return j.Advance(StateCompleted, nil)
}

// MemSink is a test sink (not a product secret store).
type MemSink struct {
	LastOp, LastUser, LastToken string
	Err                         error
}

func (s *MemSink) Deliver(operationID, username, token string) error {
	if s.Err != nil {
		return s.Err
	}
	s.LastOp, s.LastUser, s.LastToken = operationID, username, token
	return nil
}
