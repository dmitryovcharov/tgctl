package cli

import "tgctl/internal/secretsink"

// Sink kinds (cli-output-contract) — SSOT delegated to secretsink (Must 1).
const (
	SinkStdoutJSON = secretsink.KindStdoutJSON
	SinkFilePrefix = secretsink.FilePrefix
)

// ParseSink validates and normalizes a sink string.
// Returns kind ("stdout-json"|"file"), path (file only), or refuse reason.
func ParseSink(raw string) (kind, path, refuse string) {
	k, p, err := secretsink.Parse(raw)
	if err != nil {
		return "", "", secretsink.CodeOf(err)
	}
	return k, p, ""
}
