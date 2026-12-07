package secretsink

// FileSink publishes Result to a file: dest via dirfd + atomic no-replace on
// unix; on windows via held directory handle + FlushFileBuffers + no-replace rename.
type FileSink struct {
	Path string
}
