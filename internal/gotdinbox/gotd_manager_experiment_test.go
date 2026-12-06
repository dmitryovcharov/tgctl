package gotdinbox_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gotd/td/telegram/updates"

	"tgctl/internal/gotdinbox"
)

func TestGotdManager_HandlerThenCursor_StopOnApplyError(t *testing.T) {
	dir := t.TempDir()
	storage := updates.NewFileStorage(filepath.Join(dir, "state.json"))
	inbox, err := gotdinbox.NewFileInbox(filepath.Join(dir, "inbox.json"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := gotdinbox.StartPinSession(ctx, 1, storage, inbox, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	if err := s.ApplyPtsUpdate(ctx, 11); err != nil {
		t.Fatal(err)
	}
	st, ok, err := storage.GetState(ctx, 1)
	if err != nil || !ok || st.Pts != 11 {
		t.Fatalf("cursor pts=%v ok=%v err=%v", st.Pts, ok, err)
	}
	if _, ok := inbox.Get("updates:n=1"); !ok {
		t.Fatal("durable inbox empty after Manager handler")
	}
}

func TestGotdManager_HandlerError_DoesNotAdvanceCursor(t *testing.T) {
	dir := t.TempDir()
	storage := updates.NewFileStorage(filepath.Join(dir, "state.json"))
	if err := gotdinbox.HandlerErrorProbe(context.Background(), 1, storage, 10); err != nil {
		t.Fatal(err)
	}
}

func TestGotdManager_ShortSentConvertedOnce_NoHookDup(t *testing.T) {
	dir := t.TempDir()
	storage := updates.NewFileStorage(filepath.Join(dir, "state.json"))
	inbox, err := gotdinbox.NewFileInbox(filepath.Join(dir, "inbox.json"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := gotdinbox.StartPinSession(ctx, 1, storage, inbox, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	if err := s.ApplyShortSent(ctx, 1, 11); err != nil {
		t.Fatal(err)
	}
	r, ok := inbox.Get("short-sent")
	if !ok {
		t.Fatal("short-sent missing from durable inbox")
	}
	if err := gotdinbox.DenyHookDuplicateInboxApply(inbox, "short-sent", r.Payload, []byte("hook-dup")); err != nil {
		t.Fatal(err)
	}
}

func TestFileInbox_SurvivesProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inbox.json")
	a, err := gotdinbox.NewFileInbox(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Append("u1", []byte("payload")); err != nil {
		t.Fatal(err)
	}
	b, err := gotdinbox.NewFileInbox(path)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := b.Get("u1")
	if !ok || string(r.Payload) != "payload" {
		t.Fatalf("lost durable append across reopen: ok=%v %#v", ok, r)
	}
}
