package cli

import (
	"encoding/json"
	"fmt"

	"tgctl/internal/envelope"
)

// Warn writes a diagnostic line to stderr only (Deny leaking into JSON stdout).
func Warn(s Streams, msg string) {
	fmt.Fprintln(s.Err, "WARN: "+msg)
}

// emitResult writes human or JSON envelope to stdout and returns exit code.
// asJSON true → Exact one JSON envelope object + newline on stdout.
func emitResult(s Streams, asJSON bool, status envelope.Status, code, message string, retryable bool, data json.RawMessage) int {
	env, err := envelope.New(status, code, message, retryable, data)
	if err != nil {
		fail, _ := envelope.New(envelope.StatusFailed, "envelope_invariant", "envelope construction failed", false, nil)
		_ = fail.WriteJSON(s.Out)
		return fail.ExitCode()
	}
	if asJSON {
		_ = env.WriteJSON(s.Out)
		return env.ExitCode()
	}
	// Human: single line, no JSON object on stdout.
	fmt.Fprintf(s.Out, "%s %s: %s\n", env.Status, env.Code, env.Message)
	return env.ExitCode()
}

// writeErr emits via emitResult (JSON always for refuse paths that must stay
// machine-stable when asJSON; callers pass the command --json flag).
func writeResult(s Streams, asJSON bool, status envelope.Status, code, message string, retryable bool) error {
	exit := emitResult(s, asJSON, status, code, message, retryable, nil)
	if exit == 0 {
		return nil
	}
	return errExit{exit}
}

// CreateResult is the success payload for a single bot create delivery.
type CreateResult struct {
	OperationID string
	Username    string
	Token       string
}

// EmitCreateResult applies format-vs-sink roles (Must 3):
//   - file: → CLI envelope without token in data; respects --json for format
//   - stdout-json → forces JSON envelope with token + operation_id (ignore --json);
//     stderr disclosure WARN; at-least-once (Deny exactly-once naming)
func EmitCreateResult(s Streams, sink string, asJSON bool, r CreateResult) (int, error) {
	kind, _, refuse := ParseSink(sink)
	if refuse != "" {
		return 0, writeResult(s, asJSON, envelope.StatusRefused, refuse, "invalid sink", false)
	}
	switch kind {
	case "file":
		data, err := json.Marshal(map[string]string{
			"operation_id": r.OperationID,
			"username":     r.Username,
			// Deny token in data for file: sink (token lives in the sink file).
		})
		if err != nil {
			return emitResult(s, true, envelope.StatusFailed, "envelope_invariant", "marshal create data", false, nil), nil
		}
		return emitResult(s, asJSON, envelope.StatusSuccess, "bot_created", "bot create delivered to file sink", false, data), nil
	case SinkStdoutJSON:
		Warn(s, "stdout-json sink discloses token on stdout (at-least-once; consumer dedupes by operation_id)")
		data, err := json.Marshal(map[string]string{
			"operation_id": r.OperationID,
			"username":     r.Username,
			"token":        r.Token,
		})
		if err != nil {
			return emitResult(s, true, envelope.StatusFailed, "envelope_invariant", "marshal create data", false, nil), nil
		}
		// Force JSON independent of --json.
		return emitResult(s, true, envelope.StatusSuccess, "bot_created", "bot create delivered to stdout-json sink", false, data), nil
	default:
		return 0, writeResult(s, asJSON, envelope.StatusRefused, "unknown_sink", "invalid sink", false)
	}
}
