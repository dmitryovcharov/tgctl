// Package newbot owns local bot-create validation, resume-key SSOT, and dry-run
// planning for BotFather /newbot (slice 1 — no MTProto wire).
package newbot

// Refuse / envelope codes for local validate + resume seams.
const (
	CodeUsernameInvalid    = "username_invalid"
	CodeResumeMismatch     = "resume_mismatch"
	CodeOperationIDReuse   = "operation_id_reuse"
	CodeOperationIDInvalid = "operation_id_invalid"
	CodeResumeAmbiguous    = "resume_ambiguous"
	CodeUnfinished         = "journal_unfinished"
	CodeInvalidArgs        = "invalid_args"
	CodeSink               = "unknown_sink"
	// BotFather parser terminal codes (Must 2) — propagated from OnReply.
	CodeUsernameOccupied    = "username_occupied"
	CodeNameInvalid         = "name_invalid"
	CodeBotfatherUnexpected = "botfather_unexpected"
	CodeBotIdentityMismatch = "bot_identity_mismatch"
	CodeTokenParseFailed    = "token_parse_failed"
)
