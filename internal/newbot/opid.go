package newbot

import (
	"regexp"
)

// OperationIDPattern documents Exact v1 format: 1–128 chars of [A-Za-z0-9._-],
// starting with alphanumeric. Uniqueness is registry-enforced (Deny reuse of any
// previously used id, including terminal failed/completed).
// Leading/trailing whitespace is **not** stripped — Exact match only (Deny silent trim).
var OperationIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ValidateOperationID checks Exact format when an id is supplied.
// Empty string is invalid here — callers that omit the flag pass "" and skip this.
func ValidateOperationID(id string) error {
	if id == "" {
		return refuse(CodeOperationIDInvalid, "operation_id empty")
	}
	if !OperationIDPattern.MatchString(id) {
		return refuse(CodeOperationIDInvalid, "operation_id format must match [A-Za-z0-9][A-Za-z0-9._-]{0,127} (Exact; Deny whitespace trim)")
	}
	return nil
}
