package dialogue

import "strings"

// SendIntent is the Exact immutable send tuple persisted before network.
type SendIntent struct {
	Peer        string `json:"peer"`
	Message     string `json:"message"`
	RandomID    int64  `json:"random_id"`
	OperationID string `json:"operation_id"`
	Step        string `json:"step"`
	RPCStarted  bool   `json:"rpc_started"`
	MessageID   int    `json:"message_id,omitempty"`
}

// BeginSend advances idle→send_pending and returns the intent to persist.
// Caller Must durable-store the intent with the journal transition.
func (j *Journal) BeginSend(intent SendIntent) error {
	if j.tip.State != StateIdle {
		return refuse(CodeSkipIdle, "send requires durable idle tip")
	}
	if strings.TrimSpace(intent.OperationID) == "" || intent.OperationID != j.tip.OperationID {
		return refuse(CodeUnfinished, "send intent operation_id mismatch")
	}
	if intent.RandomID == 0 {
		return refuse(CodeRandomIDReuse, "random_id required")
	}
	return j.Advance(StateSendPending, nil)
}

// ResumeSend recovers send_pending after restart.
// If RPC is proven not started → safe to start once with the same intent.
// If RPC may have started → retry Only identical random_id (Deny new id /newbot).
// Unprovable outcome → dialogue_unknown.
func ResumeSend(tip State, stored, attempt SendIntent, outcomeKnown bool) error {
	if tip == StateDialogueUnknown {
		return refuse(CodeDialogueUnknown, "manual resolve required before new send")
	}
	if tip != StateSendPending {
		return refuse(CodeTransitionInvalid, "resume send requires send_pending")
	}
	if stored.RPCStarted || attempt.RPCStarted {
		if attempt.RandomID != stored.RandomID ||
			attempt.Peer != stored.Peer ||
			attempt.Message != stored.Message ||
			attempt.OperationID != stored.OperationID ||
			attempt.Step != stored.Step {
			return refuse(CodeRandomIDReuse, "maybe-started send requires identical random_id tuple")
		}
	}
	if !outcomeKnown && (stored.RPCStarted || attempt.RPCStarted) {
		return refuse(CodeDialogueUnknown, "unprovable send outcome")
	}
	return nil
}

// RefuseAutoNewBot blocks auto /newbot while dialogue_unknown.
func RefuseAutoNewBot(tip State) error {
	if tip == StateDialogueUnknown {
		return refuse(CodeDialogueUnknown, "auto /newbot denied until manual resolve")
	}
	return nil
}
