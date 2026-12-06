package newbot_test

import (
	"path/filepath"
	"testing"

	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
)

func TestValidateOperationIDWhitespaceRefused(t *testing.T) {
	for _, id := range []string{" op ", "op-1 ", " op-1", "\top-1"} {
		err := newbot.ValidateOperationID(id)
		if newbot.CodeOf(err) != newbot.CodeOperationIDInvalid {
			t.Fatalf("id=%q code=%q err=%v", id, newbot.CodeOf(err), err)
		}
	}
	if err := newbot.ValidateOperationID("op-1"); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareWhitespaceOperationIDRefused(t *testing.T) {
	dir := t.TempDir()
	_, err := newbot.Prepare(newbot.Request{
		Name:        "Demo",
		Username:    "Demo_bot",
		Sink:        "file:" + filepath.Join(dir, "t.json"),
		OperationID: " op-1 ",
	})
	if newbot.CodeOf(err) != newbot.CodeOperationIDInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestDirStoreDurableResume(t *testing.T) {
	root := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "A", Username: "Alpha_bot", Sink: "stdout-json", OperationID: "op-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newbot.EnsureDurableCreate(root, prep, newbot.Decision{
		Action: newbot.ActionCreate, OperationID: "op-1", Prepared: prep,
	}); err != nil {
		t.Fatal(err)
	}
	dec2, err := newbot.Resolve(newbot.OpenDirStore(root), prep)
	if err != nil {
		t.Fatal(err)
	}
	if dec2.Action != newbot.ActionResume || dec2.OperationID != "op-1" {
		t.Fatalf("dec=%+v", dec2)
	}

	root3 := t.TempDir()
	prep3, err := newbot.Prepare(newbot.Request{Name: "C", Username: "Charlie_bot", Sink: "stdout-json"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newbot.EnsureDurableCreate(root3, prep3, newbot.Decision{
		Action: newbot.ActionCreate, Prepared: prep3,
	}); err != nil {
		t.Fatal(err)
	}
	dec3, err := newbot.Resolve(newbot.OpenDirStore(root3), prep3)
	if err != nil {
		t.Fatal(err)
	}
	if dec3.Action != newbot.ActionResume {
		t.Fatalf("expected resume by key, got %+v", dec3)
	}
}

func TestDirStoreTerminalReuseRefused(t *testing.T) {
	root2 := t.TempDir()
	prep2, err := newbot.Prepare(newbot.Request{
		Name: "B", Username: "Bravo_bot", Sink: "stdout-json", OperationID: "op-done",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp2, ip2 := newbot.JournalPaths(root2, "op-done")
	sess, err := newbot.CreateSession(jp2, prep2, "op-done", ip2)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	if err := sess.Journal.Advance(dialogue.StatePendingResult, func(r *dialogue.Record) {
		r.Pending = &dialogue.PendingResult{
			OperationID: "op-done",
			Username:    prep2.NormalizedUsername,
			Token:       "12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz",
		}
	}); err != nil {
		t.Fatal(err)
	}
	sink := &dialogue.MemSink{}
	if err := sess.DeliverPending(sink, ""); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
	_, err = newbot.Resolve(newbot.OpenDirStore(root2), prep2)
	if newbot.CodeOf(err) != newbot.CodeOperationIDReuse {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}
