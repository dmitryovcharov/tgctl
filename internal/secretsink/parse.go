package secretsink

import "strings"

// Parse validates and normalizes a sink string (Must 1).
// Returns kind ("stdout-json"|"file"), path (file only), or refuse error.
func Parse(raw string) (kind, path string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", refuse(CodeInvalidArgs, "empty sink")
	}
	if s == KindStdoutJSON {
		return KindStdoutJSON, "", nil
	}
	if strings.HasPrefix(s, FilePrefix) {
		p := strings.TrimSpace(strings.TrimPrefix(s, FilePrefix))
		if p == "" {
			return "", "", refuse(CodeInvalidArgs, "empty file sink path")
		}
		return KindFile, p, nil
	}
	return "", "", refuse(CodeUnknownSink, "sink not in {file:<path>, stdout-json}")
}
