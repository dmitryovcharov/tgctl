package dialogue

import (
	"encoding/base64"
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
// String fields are base64 of Exact bytes — Deny json.Marshal U+FFFD collapse and
// \x1f delimiter ambiguity across peer/message.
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
func (a SendIntent) Fingerprint() string {
	b64 := base64.RawStdEncoding.EncodeToString
	raw, err := json.Marshal(intentFingerprintJSON{
		OperationID: b64([]byte(a.OperationID)),
		Step:        b64([]byte(a.Step)),
		Peer:        b64([]byte(a.Peer)),
		Message:     b64([]byte(a.Message)),
		RandomID:    a.RandomID,
	})
	if err != nil {
		// Marshal of strings/int64 cannot fail; fail-closed empty is not a valid collision key.
		return ""
	}
	return string(raw)
}

// outboundSendStates are tips that may carry a durable outbound SendIntent.
func outboundSendStates(st State) bool {
	switch st {
	case StateSendPending, StateAwaitName, StateAwaitUsername:
		return true
	default:
		return false
	}
}

// BindOutbound persists Exact send intent on await_name|await_username tip before
// network (BeginSend remains idle→send_pending only). Idempotent for SameTuple;
// replaces a prior step's intent after Reserve.
func (j *Journal) BindOutbound(intent SendIntent, ids *AccountRandomIDs) error {
	if j.torn {
		return refuse(CodeTorn, "torn journal tip; manual resolve required")
	}
	switch j.tip.State {
	case StateAwaitName, StateAwaitUsername:
		// ok
	default:
		return refuse(CodeTransitionInvalid, "BindOutbound requires await_name|await_username")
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
	if j.tip.SendIntent != nil && j.tip.SendIntent.SameTuple(intent) {
		return nil
	}
	if err := ids.Reserve(intent); err != nil {
		return err
	}
	next := j.tip
	next.Seq = j.tip.Seq + 1
	next.SchemaVersion = schemaVersion
	si := intent
	si.RPCStarted = false
	next.SendIntent = &si
	if err := j.appendCommit(next); err != nil {
		return err
	}
	j.tip = next
	return nil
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
	if !outboundSendStates(tip) {
		return refuse(CodeTransitionInvalid, "resume send requires send_pending|await_*")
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

// ResumeSend recovers outbound send after restart with Exact one-shot first start.
// Applies to send_pending|await_name|await_username tips with durable SendIntent.
// Proven not-started (!RPCStarted) → authorize once and durable-set RPCStarted.
// Already started → identical tuple retry only when outcomeKnown.
func (j *Journal) ResumeSend(attempt SendIntent, outcomeKnown bool) error {
	if j.torn {
		return refuse(CodeTorn, "torn journal tip; manual resolve required")
	}
	if j.tip.State == StateDialogueUnknown {
		return refuse(CodeDialogueUnknown, "manual resolve required before new send")
	}
	if !outboundSendStates(j.tip.State) || j.tip.SendIntent == nil {
		return refuse(CodeTransitionInvalid, "resume send requires send_pending|await_* intent")
	}
	stored := *j.tip.SendIntent
	if !stored.SameTuple(attempt) {
		return refuse(CodeRandomIDReuse, "send intent tuple mismatch vs durable stored")
	}
	if !outcomeKnown {
		// Durable dialogue_unknown — Deny leaving tip in unresolved send for retry.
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
