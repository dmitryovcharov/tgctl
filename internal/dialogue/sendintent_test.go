package dialogue_test

import (
	"testing"

	"tgctl/internal/dialogue"
)

func TestNewRandomIDRefused(t *testing.T) {
	stored := dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 11, OperationID: "op-1", Step: "newbot", RPCStarted: true,
	}
	attempt := stored
	attempt.RandomID = 12
	err := dialogue.ResumeSend(dialogue.StateSendPending, stored, attempt, true)
	if dialogue.CodeOf(err) != dialogue.CodeRandomIDReuse {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestAutoNewbotWhileUnknownRefused(t *testing.T) {
	err := dialogue.RefuseAutoNewBot(dialogue.StateDialogueUnknown)
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
	if err := dialogue.RefuseAutoNewBot(dialogue.StateSendPending); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}
