package cli

import (
	"context"
	"errors"
)

// Exact refuse codes for graceful cancel (feature:operational-reliability).
const (
	CodeOperationCanceled = "operation_canceled"
)

// cancelRefuseCode maps context cancel/deadline to a stable operator code.
func cancelRefuseCode(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return CodeOperationCanceled
	}
	return ""
}
