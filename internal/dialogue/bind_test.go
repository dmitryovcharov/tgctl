package dialogue_test

import (
	"testing"

	"tgctl/internal/dialogue"
)

func TestTextOnlyBindRefused(t *testing.T) {
	_, err := dialogue.ResolveBind([]dialogue.BindAttempt{{
		TextOnly: true,
		Key:      dialogue.BindKey{PeerID: 1, MessageID: 2},
	}})
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestDeliverBeforePendingRefused(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	sink := &dialogue.MemSink{}
	err = j.DeliverAfterPending(sink, dialogue.PendingResult{
		OperationID: "op-1", Username: "a_bot", Token: "12345:AAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	})
	if dialogue.CodeOf(err) != dialogue.CodePendingRequired {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestDeliverCompletes(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.BeginSend(dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 3, OperationID: "op-1", Step: "newbot",
	}, mustIDs(t)); err != nil {
		t.Fatal(err)
	}
	if err := j.Advance(dialogue.StatePendingResult, func(r *dialogue.Record) {
		r.Pending = &dialogue.PendingResult{
			OperationID: "op-1", Username: "a_bot", Token: "12345:AAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		}
	}); err != nil {
		t.Fatal(err)
	}
	sink := &dialogue.MemSink{}
	if err := j.DeliverAfterPending(sink, dialogue.PendingResult{OperationID: "op-1"}); err != nil {
		t.Fatal(err)
	}
	if j.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", j.Tip().State)
	}
	if sink.LastOp != "op-1" || sink.LastUser != "a_bot" {
		t.Fatalf("sink=%+v", sink)
	}
}
