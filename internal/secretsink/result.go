package secretsink

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Result is the Exact v1 file payload SSOT (Must 1 File format).
type Result struct {
	SchemaVersion int    `json:"schema_version"`
	OperationID   string `json:"operation_id"`
	Username      string `json:"username"`
	Token         string `json:"token"`
}

// NewResult builds a v1 Result or refuses empty identity fields.
func NewResult(operationID, username, token string) (Result, error) {
	if strings.TrimSpace(operationID) == "" || strings.TrimSpace(username) == "" || strings.TrimSpace(token) == "" {
		return Result{}, refuse(CodeInvalidArgs, "operation_id, username, and token required")
	}
	return Result{
		SchemaVersion: SchemaVersion,
		OperationID:   operationID,
		Username:      username,
		Token:         token,
	}, nil
}

// Equal reports Exact field equality including token (compared in memory only).
func (r Result) Equal(o Result) bool {
	return r.SchemaVersion == o.SchemaVersion &&
		r.OperationID == o.OperationID &&
		r.Username == o.Username &&
		r.Token == o.Token
}

// MarshalJSONBytes encodes Result as compact JSON object bytes.
func (r Result) MarshalJSONBytes() ([]byte, error) {
	if r.SchemaVersion != SchemaVersion {
		return nil, refuse(CodeSchemaInvalid, "unsupported schema_version for marshal")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil, refuse(CodeWriteFailed, "marshal result failed")
	}
	return b, nil
}

// ParseResult parses supported-schema payload; unknown/bare → sink_schema_invalid.
// Deny heuristic parse of unknown schema as the idempotency SSOT.
func ParseResult(raw []byte) (Result, error) {
	raw = trimSpaceBytes(raw)
	if len(raw) == 0 {
		return Result{}, refuse(CodeSchemaInvalid, "empty sink file")
	}
	// Bare token-only (no JSON object) → schema refuse.
	if raw[0] != '{' {
		return Result{}, refuse(CodeSchemaInvalid, "bare or non-object sink payload")
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Result{}, refuse(CodeSchemaInvalid, "sink payload is not JSON object")
	}
	// Exact v1 key set — unknown members Deny Exact-match idempotency SSOT.
	allowed := map[string]struct{}{
		"schema_version": {},
		"operation_id":   {},
		"username":       {},
		"token":          {},
	}
	for k := range probe {
		if _, ok := allowed[k]; !ok {
			return Result{}, refuse(CodeSchemaInvalid, "unknown sink result field")
		}
	}
	for k := range allowed {
		if _, ok := probe[k]; !ok {
			return Result{}, refuse(CodeSchemaInvalid, "missing required sink result field")
		}
	}
	svRaw := probe["schema_version"]
	var sv int
	if err := json.Unmarshal(svRaw, &sv); err != nil {
		return Result{}, refuse(CodeSchemaInvalid, "schema_version not int")
	}
	if sv != SchemaVersion {
		return Result{}, refuse(CodeSchemaInvalid, fmt.Sprintf("unsupported schema_version %d", sv))
	}
	var r Result
	if err := json.Unmarshal(raw, &r); err != nil {
		return Result{}, refuse(CodeSchemaInvalid, "sink payload decode failed")
	}
	if r.SchemaVersion != SchemaVersion ||
		strings.TrimSpace(r.OperationID) == "" ||
		strings.TrimSpace(r.Username) == "" ||
		strings.TrimSpace(r.Token) == "" {
		return Result{}, refuse(CodeSchemaInvalid, "incomplete v1 sink payload")
	}
	return r, nil
}

func trimSpaceBytes(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\t' || b[j-1] == '\n' || b[j-1] == '\r') {
		j--
	}
	return b[i:j]
}
