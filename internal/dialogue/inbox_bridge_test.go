package dialogue_test

import (
	"errors"
	"path/filepath"
	"testing"

	"tgctl/internal/dialogue"
	"tgctl/internal/gotdinbox"
)

func TestStopOnApplyRequired(t *testing.T) {
	err := dialogue.RequireProductStopOnApply(gotdinbox.ApplyConfig{StopOnApplyError: false})
	if !errors.Is(err, gotdinbox.ErrStopOnApplyRequired) {
		t.Fatalf("err=%v", err)
	}
	if err := dialogue.RequireProductStopOnApply(gotdinbox.ApplyConfig{StopOnApplyError: true}); err != nil {
		t.Fatal(err)
	}
}

func TestCursorWithoutInbox(t *testing.T) {
	p, err := dialogue.NewInboxPipeline(gotdinbox.NewMemInbox(), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = p.Gate.AckCursor("k1", 11)
	if !errors.Is(err, gotdinbox.ErrCursorWithoutInbox) {
		t.Fatalf("err=%v", err)
	}
	if err := p.ReceiveThenCursor("k1", []byte(`{}`), 11); err != nil {
		t.Fatal(err)
	}
	if p.Gate.Cursor.Pts != 11 {
		t.Fatalf("pts=%d", p.Gate.Cursor.Pts)
	}
}

func TestCrashBeforeCursorSurvives(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "inbox.json")
	inbox, err := gotdinbox.NewFileInbox(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := dialogue.NewInboxPipeline(inbox, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Durable append, crash before cursor ack.
	if err := p.Gate.HandleReceive("upd-1", []byte(`{"n":1}`)); err != nil {
		t.Fatal(err)
	}
	// Reopen = process restart.
	inbox2, err := gotdinbox.NewFileInbox(path)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := dialogue.NewInboxPipeline(inbox2, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := p2.Gate.Inbox.Get("upd-1")
	if !ok || rec.Done {
		t.Fatalf("pending lost after crash: ok=%v done=%v", ok, rec.Done)
	}
	if err := p2.Gate.AckCursor("upd-1", 20); err != nil {
		t.Fatal(err)
	}
}

func TestDuplicateAfterRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "inbox.json")
	inbox, err := gotdinbox.NewFileInbox(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := dialogue.NewInboxPipeline(inbox, nil)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"n":1}`)
	if err := p.ReceiveThenCursor("upd-2", payload, 5); err != nil {
		t.Fatal(err)
	}
	processed := 0
	if err := p.Gate.ProcessPending(func(r gotdinbox.Record) error {
		processed++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if processed != 1 {
		t.Fatalf("processed=%d", processed)
	}
	// Restart + redelivery of same key+payload (idempotent Append).
	inbox2, err := gotdinbox.NewFileInbox(path)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := dialogue.NewInboxPipeline(inbox2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p2.Gate.HandleReceive("upd-2", payload); err != nil {
		t.Fatal(err)
	}
	processed = 0
	if err := p2.Gate.ProcessPending(func(r gotdinbox.Record) error {
		processed++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if processed != 0 {
		t.Fatalf("already-done row must not reprocess: processed=%d", processed)
	}
}

func TestLostRPCNoSilentCursor(t *testing.T) {
	p, err := dialogue.NewInboxPipeline(gotdinbox.NewMemInbox(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Lost local apply: no Append, Deny silent checkpoint advance.
	err = p.Gate.AckCursor("never-appended", 99)
	if !errors.Is(err, gotdinbox.ErrCursorWithoutInbox) {
		t.Fatalf("err=%v", err)
	}
	if p.Gate.Cursor.Pts != 0 {
		t.Fatalf("cursor advanced silently: pts=%d", p.Gate.Cursor.Pts)
	}
}

func TestUpdateHookDoubleApplyRefused(t *testing.T) {
	err := dialogue.RefuseUpdateHookDoubleApply(true, true)
	if dialogue.CodeOf(err) != dialogue.CodeUpdateHookDup {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
	if err := dialogue.RefuseUpdateHookDoubleApply(true, false); err != nil {
		t.Fatal(err)
	}
}
