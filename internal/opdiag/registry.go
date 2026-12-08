// Package opdiag is the operator-diagnostics SSOT for public refuse classes
// on session / sink / journal path seams (feature:operator-diagnostics).
package opdiag

import (
	"tgctl/internal/dialogue"
	"tgctl/internal/secretsink"
	"tgctl/internal/usersession"
)

// Resource class for bounded diagnostic context (not observability).
const (
	ResourceSession  = "session"
	ResourceSink     = "sink"
	ResourceJournal  = "journal"
	ResourceDialogue = "dialogue"
)

// Class is one public diagnostic refuse class.
//
// retryable semantics (Must):
//   - Means safe re-invocation of this Exact operation in its current durable state
//     — not “the CLI command string is runnable again”.
//   - UnprovenExternal → Retryable must be false (unknown external side effect).
//   - Retryable false does not forbid a Distinct documented recovery procedure.
type Class struct {
	Code             string
	Resource         string
	OperatorAction   string
	AutoRepairUnsafe bool
	DefaultRetryable bool
	UnprovenExternal bool
}

// Taxonomy is the Exact public refuse table for platform/session/sink/journal
// operator-facing refuses. Later features that introduce new public refuse
// classes Must register here (stable code · remediation · fixture assert) —
// registering is the owning feature’s duty.
var Taxonomy = []Class{
	// Minimum actionable classes (Must 2).
	{
		Code:             usersession.RefuseBusy,
		Resource:         ResourceSession,
		OperatorAction:   "Wait for the lock holder to exit, or identify the process holding the session lock; then re-invoke the same operation.",
		DefaultRetryable: true,
	},
	{
		Code:             usersession.RefuseACL,
		Resource:         ResourceSession,
		OperatorAction:   "Check session directory/file ACL (user-only isolation); fix permissions, then re-invoke.",
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodeACLDenied,
		Resource:         ResourceSink,
		OperatorAction:   "Check file: sink parent/dest ACL; fix permissions, then re-invoke delivery (not remint).",
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseUnsafePath,
		Resource:         ResourceSession,
		OperatorAction:   "Inspect every path component for unsafe layout; choose a safe session path without .. / unexpected reparse.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseReparse,
		Resource:         ResourceSession,
		OperatorAction:   "Remove reparse/symlink/junction components from the session path; use a plain directory tree.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseSymlink,
		Resource:         ResourceSession,
		OperatorAction:   "Replace symlink session path components with a real directory/file layout.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodePathUnsafe,
		Resource:         ResourceSink,
		OperatorAction:   "Choose a safe file: sink path (no escape / unsafe components); then retry delivery only.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodePathSymlink,
		Resource:         ResourceSink,
		OperatorAction:   "Remove symlink components from the sink path; use a plain dest under an allowed parent.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseUnsupportedFS,
		Resource:         ResourceSession,
		OperatorAction:   "Move the session onto a supported filesystem (Windows: NTFS; see platform-compat-policy).",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodePlatformUnsupported,
		Resource:         ResourceSink,
		OperatorAction:   "Use a supported FS/platform for file: sink (Windows: NTFS) or an allowed sink kind.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},

	// Existing public corrupt/incompatible surfaces (Prefer Distinct class).
	{
		Code:             usersession.RefuseCorrupt,
		Resource:         ResourceSession,
		OperatorAction:   "Automatic repair is unsafe — restore session from a known-good backup or re-login Explicitly.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             dialogue.CodeSchemaUnsupported,
		Resource:         ResourceJournal,
		OperatorAction:   "Use a client that understands this journal schema_version, or start a new operation; Deny silent rewrite.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodeSchemaInvalid,
		Resource:         ResourceSink,
		OperatorAction:   "Do not hand-edit sink result JSON; remove invalid dest or use a matching schema_version client.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             dialogue.CodeDialogueUnknown,
		Resource:         ResourceDialogue,
		OperatorAction:   "Mint outcome is unproven — do not remint. Resolve manually (BotFather / journal), then resume delivery-only if pending_result exists.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
		UnprovenExternal: true,
	},

	// Additional public path/lock/FS neighbors (taxonomy completeness).
	{
		Code:             usersession.RefuseHardlink,
		Resource:         ResourceSession,
		OperatorAction:   "Replace hardlinked session path with a dedicated regular file/dir.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseDirMode,
		Resource:         ResourceSession,
		OperatorAction:   "Fix session directory mode to the documented contract, then re-invoke.",
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseFileMode,
		Resource:         ResourceSession,
		OperatorAction:   "Fix session file mode to the documented contract, then re-invoke.",
		DefaultRetryable: false,
	},
	{
		Code:             usersession.RefuseMissingPath,
		Resource:         ResourceSession,
		OperatorAction:   "Create or point --session at an existing allowed parent path.",
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodeWorktreeDenied,
		Resource:         ResourceSink,
		OperatorAction:   "Point file: sink outside the denied worktree layout.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             secretsink.CodeDestExists,
		Resource:         ResourceSink,
		OperatorAction:   "Choose a new dest or Explicitly handle existing publish; Deny overwrite of published token file.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             dialogue.CodeTorn,
		Resource:         ResourceJournal,
		OperatorAction:   "Automatic repair is unsafe — inspect torn journal; resume only when durable state is Proven.",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
	},
	{
		Code:             dialogue.CodeUnfinished,
		Resource:         ResourceJournal,
		OperatorAction:   "Resume the unfinished operation_id; Deny starting a conflicting new mint for the same username.",
		DefaultRetryable: false,
	},

	// operational-reliability public refuses (forward registration).
	{
		Code:             usersession.RefuseLockCanceled,
		Resource:         ResourceSession,
		OperatorAction:   "Lock wait was canceled — re-invoke when ready; no lock was held.",
		DefaultRetryable: true,
	},
	{
		Code:             "operation_canceled",
		Resource:         ResourceDialogue,
		OperatorAction:   "Graceful cancel — inspect journal tip; resume delivery-only if pending_result, else follow dialogue_unknown rules if send may have started.",
		DefaultRetryable: false,
		UnprovenExternal: false,
	},
	{
		Code:             "botfather_lost_reply",
		Resource:         ResourceDialogue,
		OperatorAction:   "External accept may have occurred without a client reply — treat as unproven; Deny remint (expect dialogue_unknown).",
		AutoRepairUnsafe: true,
		DefaultRetryable: false,
		UnprovenExternal: true,
	},
}

var byCode map[string]Class

func init() {
	byCode = make(map[string]Class, len(Taxonomy))
	for _, c := range Taxonomy {
		if _, dup := byCode[c.Code]; dup {
			panic("opdiag: duplicate taxonomy code " + c.Code)
		}
		byCode[c.Code] = c
	}
}

// Lookup returns the taxonomy class for code, if registered.
func Lookup(code string) (Class, bool) {
	c, ok := byCode[code]
	return c, ok
}

// Codes returns Exact registered codes (stable order = Taxonomy order).
func Codes() []string {
	out := make([]string, len(Taxonomy))
	for i, c := range Taxonomy {
		out[i] = c.Code
	}
	return out
}
