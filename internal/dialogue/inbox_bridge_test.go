package dialogue_test

import (
	"errors"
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
