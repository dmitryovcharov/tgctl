package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMapRootExecuteErrorCanceledNotInvalidArgs(t *testing.T) {
	// Family: ExecuteExit Must map context cancel to Exact operation_canceled —
	// Deny collapsing graceful cancel into invalid_args (Must 9).
	var out bytes.Buffer
	s := Streams{Out: &out, Err: &bytes.Buffer{}}
	code := mapRootExecuteError(s, context.Canceled)
	if code != 2 {
		t.Fatalf("exit=%d want refused 2", code)
	}
	if !strings.Contains(out.String(), CodeOperationCanceled) {
		t.Fatalf("stdout=%q want %s", out.String(), CodeOperationCanceled)
	}
	if strings.Contains(out.String(), "invalid_args") {
		t.Fatalf("canceled Must not map to invalid_args: %q", out.String())
	}

	out.Reset()
	code = mapRootExecuteError(s, context.DeadlineExceeded)
	if code != 2 || !strings.Contains(out.String(), CodeOperationCanceled) {
		t.Fatalf("deadline exit=%d out=%q", code, out.String())
	}

	out.Reset()
	code = mapRootExecuteError(s, errors.New("unexpected"))
	if !strings.Contains(out.String(), "invalid_args") {
		t.Fatalf("non-cancel still invalid_args, got exit=%d out=%q", code, out.String())
	}
}
