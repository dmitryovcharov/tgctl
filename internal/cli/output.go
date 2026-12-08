package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"tgctl/internal/envelope"
	"tgctl/internal/opdiag"
	"tgctl/internal/secretsink"
)

// Warn writes a diagnostic line to stderr only (Deny leaking into JSON stdout).
func Warn(s Streams, msg string) {
	fmt.Fprintln(s.Err, "WARN: "+msg)
}

// emitResult writes human or JSON envelope to stdout and returns exit code.
// asJSON true → Exact one JSON envelope object + newline on stdout.
// For refused codes registered in opdiag: retryable follows taxonomy semantics;
// Prefer bounded diagnostic context in data (operation · resource · remediation).
func emitResult(s Streams, asJSON bool, status envelope.Status, code, message string, retryable bool, data json.RawMessage) int {
	if status == envelope.StatusRefused {
		retryable = opdiag.ResolveRetryable(code, retryable)
		if data == nil {
			if ctx, ok := opdiag.BuildContext(code, ""); ok {
				if raw, err := opdiag.MarshalContextJSON(ctx); err == nil {
					data = raw
				}
			}
		}
		if !asJSON {
			if c, ok := opdiag.Lookup(code); ok && c.OperatorAction != "" {
				message = message + " — next: " + c.OperatorAction
			}
		}
	}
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
	// Human: single line, same stable code as JSON — no JSON object on stdout.
	fmt.Fprintf(s.Out, "%s %s: %s\n", env.Status, env.Code, env.Message)
	return env.ExitCode()
}

// writeResult emits via emitResult (callers pass the command --json flag).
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

// EmitCreateResult applies format-vs-sink roles:
//   - file: → secretsink.FileSink publish; CLI envelope without token in data
//   - stdout-json → secretsink.StdoutJSONSink (one JSON envelope + WARN; ignore --json)
func EmitCreateResult(s Streams, sink string, asJSON bool, r CreateResult) (int, error) {
	kind, path, refuse := ParseSink(sink)
	if refuse != "" {
		return 0, writeResult(s, asJSON, envelope.StatusRefused, refuse, "invalid sink", false)
	}
	switch kind {
	case secretsink.KindFile:
		fs := &secretsink.FileSink{Path: path}
		if err := fs.Deliver(r.OperationID, r.Username, r.Token); err != nil {
			code := secretsink.CodeOf(err)
			if code == "" {
				code = secretsink.CodeWriteFailed
			}
			return 0, writeResult(s, asJSON, envelope.StatusRefused, code, "file sink deliver failed", false)
		}
		data, err := json.Marshal(map[string]string{
			"operation_id": r.OperationID,
			"username":     r.Username,
			// Deny token in data for file: sink (token lives in the sink file).
		})
		if err != nil {
			return emitResult(s, true, envelope.StatusFailed, "envelope_invariant", "marshal create data", false, nil), nil
		}
		return emitResult(s, asJSON, envelope.StatusSuccess, "bot_created", "bot create delivered to file sink", false, data), nil
	case secretsink.KindStdoutJSON:
		// Count bytes so a failed Deliver that already touched stdout cannot
		// emit a second envelope (exactly-one JSON contract).
		cw := &countingWriter{w: s.Out}
		ss := &secretsink.StdoutJSONSink{Out: cw, Err: s.Err}
		if err := ss.Deliver(r.OperationID, r.Username, r.Token); err != nil {
			code := secretsink.CodeOf(err)
			if code == "" {
				code = secretsink.CodeWriteFailed
			}
			if cw.n > 0 {
				// Partial/torn success payload already on the wire — Deny
				// second envelope (refuse or otherwise) on the same stream.
				Warn(s, "stdout-json deliver failed after partial stdout write; no second envelope")
				return 0, errExit{envelope.ExitFor(envelope.StatusRefused, code)}
			}
			// Zero bytes written: emit Exactly one forced-JSON refuse
			// (independent of --json).
			return 0, writeResult(s, true, envelope.StatusRefused, code, "stdout-json sink deliver failed", false)
		}
		return 0, nil
	default:
		return 0, writeResult(s, asJSON, envelope.StatusRefused, secretsink.CodeUnknownSink, "invalid sink", false)
	}
}

// countingWriter tracks how many bytes reached the underlying writer.
type countingWriter struct {
	w io.Writer
	n int
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if n > 0 {
		c.n += n
	}
	return n, err
}
