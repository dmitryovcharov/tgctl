package catalog_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"tgctl/internal/catalog"
)

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return 1, nil
}

type fullNThenErr struct{}

func (fullNThenErr) Write(p []byte) (int, error) {
	return len(p), errors.New("disk full")
}

func TestPublishExactShortWriteRefused(t *testing.T) {
	err := catalog.PublishExact(shortWriter{}, []byte(`{"ok":true}`+"\n"))
	if catalog.CodeOf(err) != catalog.CodePublishFailed {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestPublishExactFullNWithErrRefused(t *testing.T) {
	err := catalog.PublishExact(fullNThenErr{}, []byte(`{"ok":true}`+"\n"))
	if catalog.CodeOf(err) != catalog.CodePublishFailed {
		t.Fatalf("code=%q err=%v", catalog.CodeOf(err), err)
	}
}

func TestPublishExactOK(t *testing.T) {
	var buf bytes.Buffer
	payload := []byte(`{"ok":true}` + "\n")
	if err := catalog.PublishExact(&buf, payload); err != nil {
		t.Fatal(err)
	}
	if buf.String() != string(payload) {
		t.Fatalf("got %q", buf.String())
	}
}

func TestMarkCompletedBeforePublicationDenied(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	prep := prepTwo(t) // stdout-json sinks
	tip, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	err = store.MarkCompleted(tip)
	if catalog.CodeOf(err) != catalog.CodeInvalidArgs {
		t.Fatalf("code=%q err=%v (Deny complete-before-publish)", catalog.CodeOf(err), err)
	}
}

func TestPublicationPhasesThenComplete(t *testing.T) {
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
	draft := []catalog.AggregateRow{{
		Index: 0, OperationID: "op-1", Username: "Alpha_bot",
		Status: "created", SinkKind: "stdout-json",
		Token: "1111111111:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa",
	}}
	if err := store.StageAggregateDraft(tip, draft); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkPublication(tip, catalog.PublicationPending); err != nil {
		t.Fatal(err)
	}
	if tip.Publication != catalog.PublicationPending {
		t.Fatalf("phase=%s", tip.Publication)
	}
	payload, err := catalog.BuildAggregateEnvelope(tip.ID, tip.AggregateDraft)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(payload), "\n") {
		t.Fatal("aggregate payload Must end with newline")
	}
	if err := store.MarkPublication(tip, catalog.PublicationAttempted); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := catalog.PublishExact(&buf, payload); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkPublication(tip, catalog.PublicationDone); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkCompleted(tip); err != nil {
		t.Fatal(err)
	}
	if tip.Status != catalog.StatusCompleted {
		t.Fatalf("status=%s", tip.Status)
	}
	if tip.AggregateDraft != nil {
		t.Fatalf("draft should clear after complete: %+v", tip.AggregateDraft)
	}
}

func TestRepublishFromDurableDraft(t *testing.T) {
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
	draft := []catalog.AggregateRow{{
		Index: 0, OperationID: "op-1", Username: "Alpha_bot",
		Status: "created", SinkKind: "stdout-json",
		Token: "1111111111:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa",
	}}
	if err := store.StageAggregateDraft(tip, draft); err != nil {
		t.Fatal(err)
	}
	_ = store.MarkPublication(tip, catalog.PublicationAttempted)
	// Simulate publish fail leaving tip unfinished with durable draft.
	reloaded, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.AggregateDraft) != 1 || reloaded.AggregateDraft[0].Token == "" {
		t.Fatalf("expected durable draft for republish: %+v", reloaded.AggregateDraft)
	}
	payload, err := catalog.BuildAggregateEnvelope(reloaded.ID, reloaded.AggregateDraft)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := catalog.PublishExact(&buf, payload); err != nil {
		t.Fatal(err)
	}
	_ = store.MarkPublication(reloaded, catalog.PublicationDone)
	if err := store.MarkCompleted(reloaded); err != nil {
		t.Fatal(err)
	}
}
