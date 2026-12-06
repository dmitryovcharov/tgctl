package catalog

import (
	"encoding/json"
	"io"

	"tgctl/internal/envelope"
)

// AggregateRow is one durable draft row for catalog stdout aggregate publish.
type AggregateRow struct {
	Index       int    `json:"index"`
	OperationID string `json:"operation_id"`
	Username    string `json:"username"`
	Status      string `json:"status"`
	Code        string `json:"code,omitempty"`
	Token       string `json:"token,omitempty"`
	SinkKind    string `json:"sink_kind"`
}

// PublishExact writes payload with Exact n == len and err == nil
// (Deny short write · full-n with non-nil err as success).
func PublishExact(w io.Writer, payload []byte) error {
	if w == nil {
		return refuse(CodeInvalidArgs, "catalog publish writer is nil")
	}
	n, err := w.Write(payload)
	if n != len(payload) {
		return refuse(CodePublishFailed, "catalog aggregate short write")
	}
	if err != nil {
		return refuse(CodePublishFailed, "catalog aggregate write error after full n")
	}
	return nil
}

// BuildAggregateEnvelope marshals the Exact one catalog success envelope
// (+ trailing newline) from a durable draft payload.
func BuildAggregateEnvelope(execID string, rows []AggregateRow) ([]byte, error) {
	data, err := json.Marshal(map[string]any{
		"catalog_execution_id": execID,
		"rows":                 rows,
	})
	if err != nil {
		return nil, refuse(CodePublishFailed, "marshal catalog aggregate data")
	}
	env, err := envelope.New(
		envelope.StatusSuccess,
		"catalog_completed",
		"catalog sequential mint completed",
		false,
		data,
	)
	if err != nil {
		return nil, refuse(CodePublishFailed, "catalog aggregate envelope refused")
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return nil, refuse(CodePublishFailed, "marshal catalog aggregate envelope")
	}
	return append(raw, '\n'), nil
}

// NeedsStdoutAggregate reports whether this execution Must run the catalog
// stdout publication phase (any stdout-json sink in the pinned plan).
func NeedsStdoutAggregate(sinkPlan []string) bool {
	for _, s := range sinkPlan {
		if s == "stdout-json" {
			return true
		}
	}
	return false
}
