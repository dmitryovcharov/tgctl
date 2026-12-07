package usersession

// Exact envelope / refuse codes for gotd-user-session seams.
const (
	RefuseSymlink     = "session_path_symlink"
	RefuseHardlink    = "session_path_hardlink"
	RefuseUnsafePath  = "session_path_unsafe"
	RefuseDirMode     = "session_dir_mode"
	RefuseFileMode    = "session_file_mode"
	RefuseCorrupt     = "session_corrupt"
	RefuseNoTTY       = "session_login_notty"
	RefuseMissingPath = "session_path_missing"
	// RefuseUnsupportedWindows — Explicit refuse for session seams without
	// unix openat/O_NOFOLLOW/flock Equivalent (Deny silent no-op / weak fallback).
	RefuseUnsupportedWindows = "session_unsupported_windows"

	CodePhoneInvalid    = "auth_phone_code_invalid"
	CodePasswordInvalid = "auth_password_invalid"
	CodeAuthFailed      = "auth_failed"
	CodeSessionReused   = "session_reused"
	CodeDryRunPlan      = "dry_run_plan"
	CodeLoginOK         = "session_login_ok"
)
