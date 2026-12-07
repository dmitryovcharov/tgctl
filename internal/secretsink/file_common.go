package secretsink

// FileSink publishes Result to a file: dest via dirfd + atomic no-replace on
// unix. On windows Deliver Explicit-refuses (no openat/atomic Equivalent).
type FileSink struct {
	Path string
}
