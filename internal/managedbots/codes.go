// Package managedbots is the Explicit managed-bots MTProto create path.
// Distinct from BotFather dialogue / bot create (Must 1).
package managedbots

// Exact refuse / success codes.
const (
	CodeMissingName                 = "missing_name"
	CodeMissingUsername             = "missing_username"
	CodeUsernameInvalid             = "username_invalid"
	CodeManagerCannotManageBots     = "manager_cannot_manage_bots"
	CodeManagerCapabilitySelfAssert = "manager_capability_self_assert"
	CodeDryRunPlan                  = "managed_dry_run_plan"
	CodeNotImplemented              = "managed_bots_not_implemented"
	CodeInvalidArgs                 = "invalid_args"
)
