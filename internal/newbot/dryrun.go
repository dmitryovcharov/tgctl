package newbot

import (
	"fmt"
	"strings"
)

// ValidateBareDryRun is local validation for Closed Exact bare `bot create --dry-run`
// (no mint flags). Succeeds only when every mint field is Exact empty.
func ValidateBareDryRun(name, username, sink, operationID string) error {
	if strings.TrimSpace(name) != "" || strings.TrimSpace(username) != "" ||
		strings.TrimSpace(sink) != "" || strings.TrimSpace(operationID) != "" {
		return refuse(CodeInvalidArgs, "bare dry-run Requires Exact empty mint flags")
	}
	return nil
}

// BareDryRunPlan is the deterministic transcript for validated bare dry-run.
func BareDryRunPlan() string {
	return "dry-run plan: bot create (no mint flags; local only)\n" +
		"steps: validate_bare_empty → (live: dialogue+sink skipped in dry-run)\n"
}

// DryRunPlan validates locally and returns a deterministic plan transcript.
// Bare (all mint fields empty) → ValidateBareDryRun + BareDryRunPlan.
// Any mint flag → Prepare + Resolve (read-only store).
func DryRunPlan(store Store, req Request) (string, error) {
	anyFlag := req.Name != "" || req.Username != "" || req.Sink != "" || req.OperationID != ""
	if !anyFlag {
		if err := ValidateBareDryRun(req.Name, req.Username, req.Sink, req.OperationID); err != nil {
			return "", err
		}
		return BareDryRunPlan(), nil
	}
	if req.Name == "" || req.Username == "" || req.Sink == "" {
		return "", refuse(CodeInvalidArgs, "dry-run with mint flags requires --name, --username, --sink")
	}
	prep, err := Prepare(req)
	if err != nil {
		return "", err
	}
	dec, err := Resolve(store, prep)
	if err != nil {
		return "", err
	}
	return PlanTranscript(prep, dec), nil
}

// PlanTranscript returns a deterministic multi-line plan for dry-run stdout message.
// Same Prepared+Decision always yields the same string (no timestamps / random).
func PlanTranscript(prep Prepared, dec Decision) string {
	var b strings.Builder
	b.WriteString("dry-run plan: bot create (local only; no MTProto; no BotFather; no sink; no durable mutate)\n")
	fmt.Fprintf(&b, "name_exact=%q\n", prep.NameExact)
	fmt.Fprintf(&b, "username_raw=%q\n", prep.RawArgs["username"])
	fmt.Fprintf(&b, "username_normalized=%q\n", prep.NormalizedUsername)
	fmt.Fprintf(&b, "sink_raw=%q\n", prep.RawArgs["sink"])
	fmt.Fprintf(&b, "sink_canonical=%q\n", prep.CanonicalSink)
	fmt.Fprintf(&b, "resume_key=%s\n", prep.ResumeKey)
	fmt.Fprintf(&b, "action=%s\n", dec.Action)
	op := dec.OperationID
	if op == "" {
		op = "(assign-on-live)"
	}
	fmt.Fprintf(&b, "operation_id=%s\n", op)
	b.WriteString("steps: validate_username → build_resume_key → resolve_create_or_resume → (live: dialogue+sink skipped in dry-run)\n")
	return b.String()
}
