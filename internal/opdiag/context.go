package opdiag

import (
	"encoding/json"
)

// Context is the bounded JSON diagnostic payload nested under envelope data
// for registered refuse classes (Prefer when --json).
//
// Exact keys only — Deny turning this into an observability dump.
type Context struct {
	Operation   string `json:"operation"`
	Resource    string `json:"resource"`
	Remediation string `json:"remediation"`
}

// ResolveRetryable applies taxonomy retryable semantics.
// UnprovenExternal (and unknown external side-effect classes) force false.
// Otherwise DefaultRetryable wins over a caller hint that would claim safe
// retry without consulting durable-state policy for registered codes.
func ResolveRetryable(code string, callerHint bool) bool {
	c, ok := Lookup(code)
	if !ok {
		// Unregistered: fail closed — never advertise retryable from a hint alone.
		return false
	}
	if c.UnprovenExternal {
		return false
	}
	return c.DefaultRetryable
}

// BuildContext returns diagnostic context for a registered code.
// operation is a short seam label (e.g. "session.lock", "sink.file").
func BuildContext(code, operation string) (Context, bool) {
	c, ok := Lookup(code)
	if !ok {
		return Context{}, false
	}
	if operation == "" {
		operation = c.Resource + ".refuse"
	}
	return Context{
		Operation:   operation,
		Resource:    c.Resource,
		Remediation: c.OperatorAction,
	}, true
}

// MarshalContextJSON encodes Context as envelope data (object, never null).
func MarshalContextJSON(ctx Context) (json.RawMessage, error) {
	return json.Marshal(ctx)
}
