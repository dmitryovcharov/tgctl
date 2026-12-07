package secretsink

// Exact refuse / failure codes for the bot-token secret sink.
const (
	CodeUnknownSink         = "unknown_sink"
	CodeInvalidArgs         = "invalid_args"
	CodeResultMismatch      = "sink_result_mismatch"
	CodeSchemaInvalid       = "sink_schema_invalid"
	CodePathUnsafe          = "sink_path_unsafe"
	CodePathSymlink         = "sink_path_symlink"
	CodeWorktreeDenied      = "sink_worktree_denied"
	CodeFileMode            = "sink_file_mode"
	CodeWriteFailed         = "sink_write_failed"
	CodePlatformUnsupported = "sink_platform_unsupported"
	CodeTokenInMessage      = "token_in_message"
	CodeDestExists          = "sink_dest_exists"
	CodeOrphanTmp           = "sink_orphan_tmp"
	CodeACLDenied           = "sink_acl_denied"
)

// Sink kinds (Must 1).
const (
	KindStdoutJSON = "stdout-json"
	KindFile       = "file"
	FilePrefix     = "file:"
)

// SchemaVersion is the Exact v1 file payload schema.
const SchemaVersion = 1

// TempPrefix is the documented own prefix for publish temps under the dest dir.
// Orphan cleanup May delete only names with this prefix after proving they are
// not the published result.
const TempPrefix = ".tgctl-sink-tmp-"
