package cli

import (
	"strings"
)

// Sink kinds (cli-output-contract) — unknown → Exact unknown_sink.
const (
	SinkStdoutJSON = "stdout-json"
	SinkFilePrefix = "file:"
)

// ParseSink validates and normalizes a sink string.
// Returns kind ("stdout-json"|"file"), path (file only), or refuse reason.
func ParseSink(raw string) (kind, path, refuse string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", "invalid_args"
	}
	if s == SinkStdoutJSON {
		return SinkStdoutJSON, "", ""
	}
	if strings.HasPrefix(s, SinkFilePrefix) {
		p := strings.TrimSpace(strings.TrimPrefix(s, SinkFilePrefix))
		if p == "" {
			return "", "", "invalid_args"
		}
		return "file", p, ""
	}
	return "", "", "unknown_sink"
}
