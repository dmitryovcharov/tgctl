package dialogue_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"tgctl/internal/dialogue"
)

func journalPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "op.journal")
}

func mustIDs(t *testing.T) *dialogue.AccountRandomIDs {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ids, err := dialogue.OpenAccountRandomIDs(filepath.Join(dir, "random_ids.json"))
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestCreateIdle(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{
		OperationID: "op-1",
		RawArgs:     map[string]string{"username": "a_bot"},
		ResumeKey:   "a_bot",
		Sink:        "file:/tmp/x",
	})
	if err != nil {
		t.Fatal(err)
	}
	if j.Tip().State != dialogue.StateIdle {
		t.Fatalf("state=%s", j.Tip().State)
	}
	j2, err := dialogue.OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if j2.Tip().State != dialogue.StateIdle || j2.Tip().OperationID != "op-1" {
		t.Fatalf("reopen tip=%+v", j2.Tip())
	}
}

func TestUndocumentedStateRefused(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	err = j.Advance(dialogue.State("await_something"), nil)
	if dialogue.CodeOf(err) != dialogue.CodeStateInvalid {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestSkipIdleRefused(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	ids := mustIDs(t)
	if err := j.BeginSend(dialogue.SendIntent{
		Peer: "botfather", Message: "/newbot", RandomID: 1, OperationID: "op-1", Step: "newbot",
	}, ids); err != nil {
		t.Fatal(err)
	}
	err = j.BeginSend(dialogue.SendIntent{
		Peer: "botfather", Message: "/newbot", RandomID: 2, OperationID: "op-1", Step: "newbot",
	}, ids)
	if dialogue.CodeOf(err) != dialogue.CodeSkipIdle {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestTornNoAutorepair(t *testing.T) {
	path := journalPath(t)
	if _, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"}); err != nil {
		t.Fatal(err)
	}
	// Append a torn partial line after intact tip.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"schema_version":1,"operation_id":"op-1","state":"send_pend`); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	j2, err := dialogue.OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if !j2.Torn() || j2.Tip().State != dialogue.StateIdle {
		t.Fatalf("torn=%v tip=%+v", j2.Torn(), j2.Tip())
	}
	err = j2.Advance(dialogue.StateSendPending, nil)
	if dialogue.CodeOf(err) != dialogue.CodeTorn {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestTTLExpireRefused(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	err = j.ExpireByAge(time.Hour)
	if dialogue.CodeOf(err) != dialogue.CodeTTLDenied {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestRemintWhileUnfinishedRefused(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := dialogue.RefuseRemint(j.Tip()); err == nil || dialogue.CodeOf(err) != dialogue.CodeUnfinished {
		t.Fatalf("err=%v", err)
	}
	ids := mustIDs(t)
	if err := j.BeginSend(dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 1, OperationID: "op-1", Step: "newbot",
	}, ids); err != nil {
		t.Fatal(err)
	}
	if err := j.MarkUnproven(); err != nil {
		t.Fatal(err)
	}
	if err := dialogue.RefuseRemint(j.Tip()); dialogue.CodeOf(err) != dialogue.CodeUnfinished {
		t.Fatalf("err=%v", err)
	}
}

func TestUnprovenIsDialogueUnknown(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	ids := mustIDs(t)
	if err := j.BeginSend(dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 9, OperationID: "op-1", Step: "newbot",
	}, ids); err != nil {
		t.Fatal(err)
	}
	err = j.Advance(dialogue.StateFailed, nil) // no ProvenNoMint
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
	if err := j.MarkUnproven(); err != nil {
		t.Fatal(err)
	}
	if j.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s", j.Tip().State)
	}
	if err := j.MarkFailedProven(); err != nil {
		t.Fatal(err)
	}
	if j.Tip().State != dialogue.StateFailed {
		t.Fatalf("state=%s", j.Tip().State)
	}
}

func TestModeRefused(t *testing.T) {
	path := journalPath(t)
	if _, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := dialogue.OpenJournal(path)
	if dialogue.CodeOf(err) != dialogue.CodeMode {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestUnsupportedSchemaRefused(t *testing.T) {
	path := journalPath(t)
	if _, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"}); err != nil {
		t.Fatal(err)
	}
	// Newer/unknown schema tip — Deny Open that would rewrite and drop semantics.
	raw := []byte(`{"schema_version":2,"operation_id":"op-1","state":"idle","seq":1,"created_at":"2020-01-01T00:00:00Z"}` + "\n")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := dialogue.OpenJournal(path)
	if dialogue.CodeOf(err) != dialogue.CodeSchemaUnsupported {
		t.Fatalf("err=%v code=%s want %s", err, dialogue.CodeOf(err), dialogue.CodeSchemaUnsupported)
	}
}
