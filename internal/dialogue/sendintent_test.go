package dialogue_test

import (
	"os"
	"path/filepath"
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

func TestResumeSendTupleEnforcedWhenNotStarted(t *testing.T) {
	stored := dialogue.SendIntent{
		Peer: "A", Message: "/newbot", RandomID: 1, OperationID: "op", Step: "create", RPCStarted: true,
	}
	attempt := stored
	attempt.Peer = "B"
	attempt.RandomID = 2
	err := dialogue.ResumeSend(dialogue.StateSendPending, stored, attempt, true)
	if dialogue.CodeOf(err) != dialogue.CodeRandomIDReuse {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestUnprovableSendOutcomeRefused(t *testing.T) {
	stored := dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 1, OperationID: "op", Step: "create", RPCStarted: true,
	}
	err := dialogue.ResumeSend(dialogue.StateSendPending, stored, stored, false)
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestResumeSendFreeRejectsUnmarkedFirstStart(t *testing.T) {
	intent := dialogue.SendIntent{
		Peer: "botfather", Message: "/newbot", RandomID: 12345, OperationID: "op-1", Step: "create", RPCStarted: false,
	}
	err := dialogue.ResumeSend(dialogue.StateSendPending, intent, intent, true)
	if dialogue.CodeOf(err) != dialogue.CodeSendStartOnce {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
	// Repeated pure checks Must not return nil (Deny multi first-start authorize).
	err = dialogue.ResumeSend(dialogue.StateSendPending, intent, intent, true)
	if dialogue.CodeOf(err) != dialogue.CodeSendStartOnce {
		t.Fatalf("second err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestJournalResumeUnprovableJournalsUnknown(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	intent := dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 7, OperationID: "op-1", Step: "create",
	}
	if err := j.BeginSend(intent, mustIDs(t)); err != nil {
		t.Fatal(err)
	}
	err = j.ResumeSend(intent, false)
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
	if j.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s want dialogue_unknown", j.Tip().State)
	}
	j2, err := dialogue.OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if j2.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("reopen state=%s", j2.Tip().State)
	}
	// Subsequent resume Must require manual resolve — not send_pending retry.
	err = j2.ResumeSend(intent, true)
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
}

func TestJournalResumeSendFirstStartOnce(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	intent := dialogue.SendIntent{
		Peer: "botfather", Message: "/newbot", RandomID: 12345, OperationID: "op-1", Step: "create",
	}
	if err := j.BeginSend(intent, mustIDs(t)); err != nil {
		t.Fatal(err)
	}
	if j.Tip().SendIntent.RPCStarted {
		t.Fatal("BeginSend Must not mark RPC started")
	}
	if err := j.ResumeSend(intent, true); err != nil {
		t.Fatal(err)
	}
	if !j.Tip().SendIntent.RPCStarted {
		t.Fatal("first ResumeSend Must durable-mark RPCStarted")
	}
	// Second recovery: identical retry path (already started).
	if err := j.ResumeSend(intent, true); err != nil {
		t.Fatal(err)
	}
	j2, err := dialogue.OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if !j2.Tip().SendIntent.RPCStarted {
		t.Fatal("RPCStarted Must survive reopen")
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

func TestFingerprintDelimiterAmbiguity(t *testing.T) {
	a := dialogue.SendIntent{
		OperationID: "op", Step: "create", Peer: "peer\x1fmessage", Message: "text", RandomID: 42,
	}
	b := dialogue.SendIntent{
		OperationID: "op", Step: "create", Peer: "peer", Message: "message\x1ftext", RandomID: 42,
	}
	if a.Fingerprint() == b.Fingerprint() {
		t.Fatal("Fingerprint Must distinguish delimiter-injected peer/message")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	reg, err := dialogue.OpenAccountRandomIDs(filepath.Join(dir, "random_ids.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Reserve(a); err != nil {
		t.Fatal(err)
	}
	err = reg.Reserve(b)
	if dialogue.CodeOf(err) != dialogue.CodeRandomIDCollision {
		t.Fatalf("err=%v code=%s — distinct intents Must collide on same random_id", err, dialogue.CodeOf(err))
	}
}

func TestRandomIDRegistryMalformedRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	bodies := []string{
		`null`,
		`{}`,
		`{"used":null}`,
		``,
		`{"used":{"123":"a"},"used":{}}`,
		`{"used":{"1":"intent-A","01":"intent-B"}}`,
	}
	for _, body := range bodies {
		path := filepath.Join(dir, "bad.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := dialogue.OpenAccountRandomIDs(path)
		if dialogue.CodeOf(err) != dialogue.CodeTorn {
			t.Fatalf("body=%q err=%v code=%s", body, err, dialogue.CodeOf(err))
		}
	}
}

func TestRandomIDNotUniqueRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "random_ids.json")
	a, err := dialogue.OpenAccountRandomIDs(path)
	if err != nil {
		t.Fatal(err)
	}
	first := dialogue.SendIntent{RandomID: 42, OperationID: "op-1", Step: "name", Peer: "bf", Message: "n"}
	if err := a.Reserve(first); err != nil {
		t.Fatal(err)
	}
	err = a.Reserve(dialogue.SendIntent{RandomID: 42, OperationID: "op-1", Step: "username", Peer: "bf", Message: "u"})
	if dialogue.CodeOf(err) != dialogue.CodeRandomIDCollision {
		t.Fatalf("err=%v code=%s", err, dialogue.CodeOf(err))
	}
	b, err := dialogue.OpenAccountRandomIDs(path)
	if err != nil {
		t.Fatal(err)
	}
	err = b.Reserve(dialogue.SendIntent{RandomID: 42, OperationID: "op-3", Step: "x", Peer: "bf", Message: "m"})
	if dialogue.CodeOf(err) != dialogue.CodeRandomIDCollision {
		t.Fatalf("reopen err=%v code=%s", err, dialogue.CodeOf(err))
	}
	if err := b.Reserve(first); err != nil {
		t.Fatal(err)
	}
}

func TestBeginSendPersistsIntent(t *testing.T) {
	path := journalPath(t)
	j, err := dialogue.Create(path, dialogue.CreateOpts{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}
	intent := dialogue.SendIntent{
		Peer: "bf", Message: "/newbot", RandomID: 99, OperationID: "op-1", Step: "newbot",
	}
	if err := j.BeginSend(intent, mustIDs(t)); err != nil {
		t.Fatal(err)
	}
	if j.Tip().SendIntent == nil || !j.Tip().SendIntent.SameTuple(intent) {
		t.Fatalf("send intent not persisted: %+v", j.Tip().SendIntent)
	}
	j2, err := dialogue.OpenJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	if j2.Tip().SendIntent == nil || !j2.Tip().SendIntent.SameTuple(intent) {
		t.Fatalf("reopen lost send intent: %+v", j2.Tip().SendIntent)
	}
}
