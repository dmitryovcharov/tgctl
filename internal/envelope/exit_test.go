package envelope

import "testing"

func TestExitForClasses(t *testing.T) {
	if got := ExitFor(StatusSuccess, "dry_run_plan"); got != ExitSuccess {
		t.Fatalf("success: got %d", got)
	}
	if got := ExitFor(StatusRefused, "invalid_args"); got != ExitRefused {
		t.Fatalf("refused: got %d", got)
	}
	if got := ExitFor(StatusFailed, "envelope_invariant"); got != ExitFailed {
		t.Fatalf("internal failed: got %d", got)
	}
	if got := ExitFor(StatusFailed, "telegram_rpc"); got != ExitExternal {
		t.Fatalf("external failed: got %d want %d", got, ExitExternal)
	}
	if got := ExitFor(StatusFailed, "network_error"); got != ExitExternal {
		t.Fatalf("network: got %d", got)
	}
}

func TestEnvelopeExitCodeUsesCode(t *testing.T) {
	env := MustNew(StatusFailed, "telegram_rpc", "rpc failed", true, nil)
	if env.ExitCode() != ExitExternal {
		t.Fatalf("got %d", env.ExitCode())
	}
}
