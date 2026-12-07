// Package broadcast validates and plans Bot API send/broadcast over mint tokens.
// Distinct from BotFather mint / catalog run (Must 1).
package broadcast

// Exact refuse / success codes for broadcast seams.
const (
	CodeMissingToken              = "missing_bot_token"
	CodeTokenInvalid              = "bot_token_invalid"
	CodeMissingDest               = "missing_dest"
	CodeDestInvalid               = "dest_invalid"
	CodeMissingText               = "missing_text"
	CodeDryRunPlan                = "broadcast_dry_run_plan"
	CodeNotImplemented            = "broadcast_not_implemented"
	CodeInvalidArgs               = "invalid_args"
	CodeCatalogTokenUnbound       = "catalog_token_unbound"
	CodeMissingCatalogExecution   = "missing_catalog_execution"
	CodeMissingCatalogBot         = "missing_catalog_bot"
	CodeCatalogExecutionUnknown   = "catalog_execution_unknown"
	CodeCatalogExecutionNotClosed = "catalog_execution_not_closed"
	CodeCatalogBotUnknown         = "catalog_bot_unknown"
	CodeCatalogTokenUnavailable   = "catalog_token_unavailable"
	CodeCatalogTokenMismatch      = "catalog_token_mismatch"
)
