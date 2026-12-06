package dialogue

import (
	"encoding/json"
	"strings"
)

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

// intentFingerprintJSON is the Exact injective encoding of immutable send fields.
// JSON string escaping Denies \x1f delimiter ambiguity across peer/message.
type intentFingerprintJSON struct {
	OperationID string `json:"operation_id"`
	Step        string `json:"step"`
	Peer        string `json:"peer"`
	Message     string `json:"message"`
	RandomID    int64  `json:"random_id"`
}

// SameTuple reports Exact equality of the immutable send fields (not RPCStarted/MessageID).
func (a SendIntent) SameTuple(b SendIntent) bool {
	return a.Peer == b.Peer &&
		a.Message == b.Message &&
		a.RandomID == b.RandomID &&
		a.OperationID == b.OperationID &&
		a.Step == b.Step
}

// Fingerprint is the durable identity of one intent for random_id uniqueness.
// Canonical JSON — Deny delimiter-ambiguous string joins.
func (a SendIntent) Fingerprint() string {
	raw, err := json.Marshal(intentFingerprintJSON{
		OperationID: a.OperationID,
		Step:        a.Step,
		Peer:        a.Peer,
		Message:     a.Message,
		RandomID:    a.RandomID,
	})
	if err != nil {
		// Marshal of strings/int64 cannot fail; fail-closed empty is not a valid collision key.
		return ""
	}
	return string(raw)
}

// BeginSend advances idle→send_pending after reserving random_id and durable-storing the intent.
func (j *Journal) BeginSend(intent SendIntent, ids *AccountRandomIDs) error {
	if j.tip.State != StateIdle {
		return refuse(CodeSkipIdle, "send requires durable idle tip")
	}
	if strings.TrimSpace(intent.OperationID) == "" || intent.OperationID != j.tip.OperationID {
		return refuse(CodeUnfinished, "send intent operation_id mismatch")
	}
	if intent.RandomID == 0 {
		return refuse(CodeRandomIDReuse, "random_id required")
	}
	if strings.TrimSpace(intent.Step) == "" || strings.TrimSpace(intent.Peer) == "" {
		return refuse(CodeTransitionInvalid, "send intent peer/step required")
	}
	if ids == nil {
		return refuse(CodeRandomIDCollision, "account random_id registry required")
	}
	if err := ids.Reserve(intent); err != nil {
		return err
	}
	stored := intent
	return j.Advance(StateSendPending, func(r *Record) {
		cp := stored
		r.SendIntent = &cp
	})
}

// ResumeSend validates send_pending recovery for the **already-started** retry path
// (stored.RPCStarted=true). First start (!RPCStarted) Must go through
// Journal.ResumeSend, which durable-marks RPCStarted — Deny repeated nil
// authorizations of a one-shot first RPC via this pure check.
func ResumeSend(tip State, stored, attempt SendIntent, outcomeKnown bool) error {
	if tip == StateDialogueUnknown {
		return refuse(CodeDialogueUnknown, "manual resolve required before new send")
	}
	if tip != StateSendPending {
		return refuse(CodeTransitionInvalid, "resume send requires send_pending")
	}
	if !stored.SameTuple(attempt) {
		return refuse(CodeRandomIDReuse, "send intent tuple mismatch vs durable stored")
	}
	if !outcomeKnown {
		return refuse(CodeDialogueUnknown, "unprovable send outcome")
	}
	if !stored.RPCStarted {
		return refuse(CodeSendStartOnce, "first start requires Journal.ResumeSend durable mark")
	}
	return nil
}

// ResumeSend recovers send_pending after restart with Exact one-shot first start.
// Proven not-started (!RPCStarted) → authorize once and durable-set RPCStarted.
// Already started → identical tuple retry only when outcomeKnown.
func (j *Journal) ResumeSend(attempt SendIntent, outcomeKnown bool) error {
	if j.torn {
		return refuse(CodeTorn, "torn journal tip; manual resolve required")
	}
	if j.tip.State == StateDialogueUnknown {
		return refuse(CodeDialogueUnknown, "manual resolve required before new send")
	}
	if j.tip.State != StateSendPending || j.tip.SendIntent == nil {
		return refuse(CodeTransitionInvalid, "resume send requires send_pending intent")
	}
	stored := *j.tip.SendIntent
	if !stored.SameTuple(attempt) {
		return refuse(CodeRandomIDReuse, "send intent tuple mismatch vs durable stored")
	}
	if !outcomeKnown {
		// Durable dialogue_unknown — Deny leaving tip in send_pending for retry.
		if err := j.MarkUnproven(); err != nil {
			return err
		}
		return refuse(CodeDialogueUnknown, "unprovable send outcome")
	}
	if stored.RPCStarted {
		return nil
	}
	return j.markSendRPCStarted(stored)
}

func (j *Journal) markSendRPCStarted(stored SendIntent) error {
	next := j.tip
	next.Seq = j.tip.Seq + 1
	next.SchemaVersion = schemaVersion
	si := stored
	si.RPCStarted = true
	next.SendIntent = &si
	if err := j.appendCommit(next); err != nil {
		return err
	}
	j.tip = next
	return nil
}

// RefuseAutoNewBot blocks auto /newbot while dialogue_unknown.
func RefuseAutoNewBot(tip State) error {
	if tip == StateDialogueUnknown {
		return refuse(CodeDialogueUnknown, "auto /newbot denied until manual resolve")
	}
	return nil
}
