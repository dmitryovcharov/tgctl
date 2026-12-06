package secretsink

import (
	"encoding/json"
	"fmt"
	"io"

	"tgctl/internal/envelope"
)

// StdoutJSONSink delivers one JSON envelope with token in data (at-least-once).
// Success only when the full payload write returns n == len and err == nil.
// Not safe storage — Deny exactly-once naming. Implements dialogue.Sink.
type StdoutJSONSink struct {
	Out io.Writer
	Err io.Writer
}

// Deliver writes exactly one envelope (+ trailing newline) and a stderr WARN.
func (s *StdoutJSONSink) Deliver(operationID, username, token string) error {
	if s == nil || s.Out == nil {
		return refuse(CodeInvalidArgs, "stdout-json sink requires Out writer")
	}
	want, err := NewResult(operationID, username, token)
	if err != nil {
		return err
	}
	data, err := json.Marshal(map[string]string{
		"operation_id": want.OperationID,
		"username":     want.Username,
		"token":        want.Token,
	})
	if err != nil {
		return refuse(CodeWriteFailed, "marshal stdout-json data failed")
	}
	env, err := envelope.New(
		envelope.StatusSuccess,
		"bot_created",
		"bot create delivered to stdout-json sink",
		false,
		data,
	)
	if err != nil {
		// envelope.New refuses token-in-message; surface as token_in_message.
		if err == envelope.ErrTokenInMessage {
			return refuse(CodeTokenInMessage, "token denied in envelope message")
		}
		return refuse(CodeWriteFailed, "envelope construction failed")
	}
	if s.Err != nil {
		fmt.Fprintln(s.Err, "WARN: stdout-json sink discloses token on stdout (at-least-once; consumer dedupes by operation_id)")
	}
	payload, err := json.Marshal(env)
	if err != nil {
		return refuse(CodeWriteFailed, "marshal envelope failed")
	}
	payload = append(payload, '\n')
	return writeExact(s.Out, payload)
}

// writeExact requires n == len(payload) and err == nil (Must 1 stdout-json).
// A writer that returns full-n with non-nil err is still a failure.
func writeExact(w io.Writer, payload []byte) error {
	n, err := w.Write(payload)
	if n != len(payload) {
		return refuse(CodeWriteFailed, "stdout-json short write")
	}
	if err != nil {
		return refuse(CodeWriteFailed, "stdout-json write error after full n")
	}
	return nil
}
