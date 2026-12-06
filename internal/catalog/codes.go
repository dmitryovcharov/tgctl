package catalog

// Exact refuse / success codes for declarative mint catalog.
const (
	CodeInvalidArgs              = "invalid_args"
	CodeUnknownKey               = "catalog_unknown_key"
	CodeSinkXor                  = "sink_xor_violation"
	CodeMissingSink              = "missing_sink"
	CodeSinkTemplateInvalid      = "sink_template_invalid"
	CodeSinkDuplicateFile        = "sink_duplicate_file"
	CodeUsernameDuplicate        = "username_duplicate"
	CodeNameInvalid              = "name_invalid"
	CodeFingerprintMismatch      = "catalog_fingerprint_mismatch"
	CodeSinkPlanMismatch         = "catalog_sink_plan_mismatch"
	CodeTipUnreadable            = "catalog_tip_unreadable"
	CodeResumeAmbiguous          = "catalog_resume_ambiguous"
	CodeRemintDenied             = "catalog_remint_denied"
	CodeNewExecutionRequired     = "catalog_new_execution_required"
	CodeUnfinished               = "catalog_unfinished"
	CodeMintNotDelivery          = "mint_not_delivery"
	CodeCollectorStdoutForbidden = "collector_stdout_forbidden"
	CodePublishFailed            = "catalog_publish_failed"
	CodeDryRunPlan               = "dry_run_plan"
)

// Publication phase SSOT on durable tip (Must 3 catalog stdout).
const (
	PublicationPending   = "publication_pending"
	PublicationAttempted = "publication_attempted"
	PublicationDone      = "publication_done"
)

// SchemaVersion is the Exact v1 catalog fingerprint schema.
const SchemaVersion = 1

// Documented sink-template placeholders (Must 1) — Deny undocumented tokens.
const (
	PlaceholderU = "{u}" // normalized username
	PlaceholderN = "{n}" // path-safe name
)
