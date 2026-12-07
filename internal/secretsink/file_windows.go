//go:build windows

package secretsink

// Deliver Explicit-refuses on windows — Deny pathname fallbacks that look like
// a durable atomic file sink without openat/no-replace Equivalent.
func (f *FileSink) Deliver(operationID, username, token string) error {
	_, _, _ = operationID, username, token
	_ = f
	return refuse(CodePlatformUnsupported, "file sink unsupported on windows (no openat/atomic no-replace Equivalent)")
}
