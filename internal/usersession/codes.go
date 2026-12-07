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
	// RefuseUnsupportedWindows — legacy Explicit refuse code retained for
	// envelope stability; windows-session-native uses handle-relative Win32/NT
	// seams instead of this refuse as the mint path.
	RefuseUnsupportedWindows = "session_unsupported_windows"

	// Windows-native refuse codes (feature:windows-session-native).
	RefuseReparse       = "session_path_reparse"
	RefuseUnsupportedFS = "session_unsupported_fs"
	RefuseACL           = "session_acl_denied"

	CodePhoneInvalid    = "auth_phone_code_invalid"
	CodePasswordInvalid = "auth_password_invalid"
	CodeAuthFailed      = "auth_failed"
	CodeSessionReused   = "session_reused"
	CodeDryRunPlan      = "dry_run_plan"
	CodeLoginOK         = "session_login_ok"
)
