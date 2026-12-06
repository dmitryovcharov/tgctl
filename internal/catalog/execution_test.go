package catalog_test

import (
	"testing"

	"tgctl/internal/catalog"
)

func prepTwo(t *testing.T) catalog.Prepared {
	t.Helper()
	cf := catalog.File{Bots: []catalog.Row{
		{Name: "A", Username: "Alpha_bot", Sink: "stdout-json"},
		{Name: "B", Username: "Beta_bot", Sink: "stdout-json"},
	}}
	prep, err := catalog.Preflight(cf, "")
	if err != nil {
		t.Fatal(err)
	}
	return prep
}

func TestFingerprintMismatch(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-1",
			Fingerprint: "deadbeef",
			Status:      catalog.StatusUnfinished,
		},
	}
	err := catalog.CheckResume(store, prep, false)
	if catalog.CodeOf(err) != catalog.CodeFingerprintMismatch {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestNewExecutionUnfinished(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-1",
			Fingerprint: prep.Fingerprint,
			Status:      catalog.StatusDialogueUnknown,
		},
	}
	err := catalog.CheckResume(store, prep, true)
	if catalog.CodeOf(err) != catalog.CodeUnfinished {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestResumeMatchingFingerprintOK(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-1",
			Fingerprint: prep.Fingerprint,
			SinkPlan:    catalog.NormalizedSinkPlan(prep),
			Status:      catalog.StatusUnfinished,
		},
	}
	if err := catalog.CheckResume(store, prep, false); err != nil {
		t.Fatal(err)
	}
}

func TestCheckResumeEmptyFingerprintRefused(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-1",
			Fingerprint: "",
			SinkPlan:    catalog.NormalizedSinkPlan(prep),
			Status:      catalog.StatusUnfinished,
		},
	}
	err := catalog.CheckResume(store, prep, false)
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestCheckResumeUnknownStatusRefused(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-1",
			Fingerprint: prep.Fingerprint,
			SinkPlan:    catalog.NormalizedSinkPlan(prep),
			Status:      catalog.ExecutionStatus("weird"),
		},
	}
	err := catalog.CheckResume(store, prep, true)
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v (Deny unknown status as terminal)", catalog.CodeOf(err), err)
	}
}

func TestCheckResumeRemintPriorSuccessRefused(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:     "exec-done",
			Status: catalog.StatusCompleted,
		},
		PriorSuccessUser: map[string]struct{}{
			prep.Rows[0].NormUsername: {},
		},
	}
	// Explicit --new-execution required; remint still Deny.
	err := catalog.CheckResume(store, prep, true)
	if catalog.CodeOf(err) != catalog.CodeRemintDenied {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestCheckResumeTerminalRequiresNewExecution(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-done",
			Fingerprint: prep.Fingerprint,
			SinkPlan:    catalog.NormalizedSinkPlan(prep),
			Status:      catalog.StatusFailed,
		},
	}
	err := catalog.CheckResume(store, prep, false)
	if catalog.CodeOf(err) != catalog.CodeNewExecutionRequired {
		t.Fatalf("code=%q err=%v (Deny auto-new after terminal tip)", catalog.CodeOf(err), err)
	}
	if err := catalog.CheckResume(store, prep, true); err != nil {
		t.Fatalf("with --new-execution: %v", err)
	}
}
