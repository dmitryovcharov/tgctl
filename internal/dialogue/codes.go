// Package dialogue owns the BotFather operation journal, send-intent recovery,
// inbox bridge, and delivery contract (sink implements bytes later).
package dialogue

// State is the Exact closed journal state set for v1.
type State string

const (
	StateIdle            State = "idle"
	StateSendPending     State = "send_pending"
	StateAwaitName       State = "await_name"
	StateAwaitUsername   State = "await_username"
	StatePendingResult   State = "pending_result"
	StateCompleted       State = "completed"
	StateDialogueUnknown State = "dialogue_unknown"
	StateFailed          State = "failed"
)

// ExactStates is the closed set — Deny open await_* / undocumented values.
var ExactStates = map[State]struct{}{
	StateIdle:            {},
	StateSendPending:     {},
	StateAwaitName:       {},
	StateAwaitUsername:   {},
	StatePendingResult:   {},
	StateCompleted:       {},
	StateDialogueUnknown: {},
	StateFailed:          {},
}

// Refuse / envelope codes for dialogue seams.
const (
	CodeStateInvalid      = "journal_state_invalid"
	CodeSchemaUnsupported = "journal_schema_unsupported"
	CodeSkipIdle          = "journal_skip_idle"
	CodeTorn              = "journal_torn"
	CodeTTLDenied         = "journal_ttl_denied"
	CodeUnfinished        = "journal_unfinished"
	CodeMode              = "journal_mode"
	CodeDurability        = "journal_durability_unsupported"
	CodeDialogueUnknown   = "dialogue_unknown"
	CodeRandomIDReuse     = "send_random_id_reuse"
	CodeRandomIDCollision = "send_random_id_collision"
	CodePendingRequired   = "pending_result_required"
	CodeTransitionInvalid = "journal_transition_invalid"
	CodeUpdateHookDup     = "update_hook_double_apply"
	CodeSendStartOnce     = "send_start_once"
)
