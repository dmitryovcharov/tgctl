package catalog_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tgctl/internal/catalog"
)

func TestDirStorePersistsSinkPlan(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	prep := prepTwo(t)
	tip, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	want := catalog.NormalizedSinkPlan(prep)
	if !sinkPlansEq(tip.SinkPlan, want) {
		t.Fatalf("sink_plan=%v want=%v", tip.SinkPlan, want)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".tgctl", "catalog", tip.ID, "tip.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(string(raw), `"sink_plan"`, `"stdout-json"`) {
		t.Fatalf("tip.json missing sink_plan: %s", raw)
	}
}

func TestDirStoreCorruptTipRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(store.Root, "cat-corrupt")
	if err := os.MkdirAll(execDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(execDir, "tip.json"), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
	prep := prepTwo(t)
	_, err = store.BeginOrResume(prep, false)
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("BeginOrResume code=%q err=%v (Deny silent new execution)", catalog.CodeOf(err), err)
	}
}

func TestDirStoreMissingTipRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(store.Root, "cat-empty")
	if err := os.MkdirAll(execDir, 0o700); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestDirStoreTipMissingSinkPlanRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(store.Root, "cat-nosink")
	if err := os.MkdirAll(execDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"cat-nosink","fingerprint":"abc","status":"unfinished"}`
	if err := os.WriteFile(filepath.Join(execDir, "tip.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestCheckResumeSinkPlanMismatch(t *testing.T) {
	prep := prepTwo(t)
	store := &catalog.MemStore{
		HasTip: true,
		Tip: catalog.ExecutionTip{
			ID:          "exec-1",
			Fingerprint: prep.Fingerprint,
			SinkPlan:    []string{"file:/tmp/other.json", "stdout-json"},
			Status:      catalog.StatusUnfinished,
		},
	}
	err := catalog.CheckResume(store, prep, false)
	if catalog.CodeOf(err) != catalog.CodeSinkPlanMismatch {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestDirStoreCreatedWithoutOpIDRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(store.Root, "cat-noop")
	if err := os.MkdirAll(execDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"cat-noop","fingerprint":"fp","sink_plan":["stdout-json"],"usernames":["AlphaCatBot"],"status":"unfinished","prior_execution_ids":[],"row_records":[],"row_status":{"0":"created"}}`
	if err := os.WriteFile(filepath.Join(execDir, "tip.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
	tip := &catalog.TipFile{
		ID: "x", Fingerprint: "fp", SinkPlan: []string{"stdout-json"},
		Status: catalog.StatusUnfinished, RowStatus: map[string]string{"0": "created"},
	}
	if tip.RowCompleted(0) {
		t.Fatal("RowCompleted Must be false without durable operation_id")
	}
}

func TestDirStoreMultipleUnfinishedRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"cat-a", "cat-b"} {
		execDir := filepath.Join(store.Root, id)
		if err := os.MkdirAll(execDir, 0o700); err != nil {
			t.Fatal(err)
		}
		body := `{"id":"` + id + `","fingerprint":"fp-` + id + `","sink_plan":["stdout-json"],"usernames":[],"status":"unfinished","prior_execution_ids":[],"row_records":[]}`
		if err := os.WriteFile(filepath.Join(execDir, "tip.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeResumeAmbiguous {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
	prep := prepTwo(t)
	_, err = store.BeginOrResume(prep, false)
	if catalog.CodeOf(err) != catalog.CodeResumeAmbiguous {
		t.Fatalf("BeginOrResume code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestMarkRowCreatedRequiresOpID(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	prep := prepTwo(t)
	tip, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	err = store.MarkRow(tip, 0, "", "created")
	if catalog.CodeOf(err) != catalog.CodeInvalidArgs {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestMarkRowSkippedRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	prep := prepTwo(t)
	tip, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	// Even with a fabricated op id, skipped Must not become durable.
	err = store.MarkRow(tip, 0, "op-skip", "skipped")
	if catalog.CodeOf(err) != catalog.CodeInvalidArgs {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
	if err := store.MarkRow(tip, 0, "op-1", "created"); err != nil {
		t.Fatal(err)
	}
	// Still refuse durable skipped after created (runtime skipped uses RowCompleted).
	err = store.MarkRow(tip, 0, "op-1", "skipped")
	if catalog.CodeOf(err) != catalog.CodeInvalidArgs {
		t.Fatalf("after-created code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestDirStoreDurableSkippedTipRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(store.Root, "cat-skip")
	if err := os.MkdirAll(execDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"cat-skip","fingerprint":"fp","sink_plan":["stdout-json"],"usernames":["AlphaCatBot"],"status":"unfinished","prior_execution_ids":[],"row_records":[],"row_ops":{"0":"op-1"},"row_status":{"0":"skipped"}}`
	if err := os.WriteFile(filepath.Join(execDir, "tip.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestDirStoreUnknownStatusRefused(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Join(store.Root, "cat-weird")
	if err := os.MkdirAll(execDir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"cat-weird","fingerprint":"fp","sink_plan":["stdout-json"],"usernames":[],"status":"weird_terminal","prior_execution_ids":[],"row_records":[]}`
	if err := os.WriteFile(filepath.Join(execDir, "tip.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = store.UnfinishedTip()
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("code=%q err=%v (Deny unknown status bypass)", catalog.CodeOf(err), err)
	}
	prep := prepTwo(t)
	_, err = store.BeginOrResume(prep, false)
	if catalog.CodeOf(err) != catalog.CodeTipUnreadable {
		t.Fatalf("BeginOrResume code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestDirStoreNewExecutionLinksPriorHistory(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	prep := prepTwo(t)
	tip1, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MarkRow(tip1, 0, "op-prior-0", "created"); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkPublication(tip1, catalog.PublicationDone); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkCompleted(tip1); err != nil {
		t.Fatal(err)
	}
	// Without --new-execution, terminal tip Must not auto-allocate a new id.
	_, err = store.BeginOrResume(prep, false)
	if catalog.CodeOf(err) != catalog.CodeNewExecutionRequired {
		t.Fatalf("implicit new code=%q err=%v", catalog.CodeOf(err), err)
	}
	// Same catalog + --new-execution still includes prior successful username → remint Deny.
	_, err = store.BeginOrResume(prep, true)
	if catalog.CodeOf(err) != catalog.CodeRemintDenied {
		t.Fatalf("same-catalog remint code=%q err=%v", catalog.CodeOf(err), err)
	}
	// Explicit --new-execution + catalog excluding prior successful username.
	cf := catalog.File{Bots: []catalog.Row{
		{Name: "B", Username: "Beta_bot", Sink: "stdout-json"},
	}}
	prepB, err := catalog.Preflight(cf, "")
	if err != nil {
		t.Fatal(err)
	}
	tip2, err := store.BeginOrResume(prepB, true)
	if err != nil {
		t.Fatal(err)
	}
	if tip2.ID == tip1.ID {
		t.Fatal("expected new execution id after completed tip")
	}
	foundPrior := false
	for _, id := range tip2.PriorExecutionIDs {
		if id == tip1.ID {
			foundPrior = true
			break
		}
	}
	if !foundPrior {
		t.Fatalf("prior_execution_ids=%v missing %s", tip2.PriorExecutionIDs, tip1.ID)
	}
	foundExclude := false
	for _, rec := range tip2.RowRecords {
		if rec.PriorExecutionID == tip1.ID && rec.Index == 0 && rec.OperationID == "op-prior-0" &&
			rec.Outcome == "created" && rec.Record == catalog.RecordExclude {
			foundExclude = true
			break
		}
	}
	if !foundExclude {
		t.Fatalf("row_records=%v missing exclude link", tip2.RowRecords)
	}
}

func sinkPlansEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
