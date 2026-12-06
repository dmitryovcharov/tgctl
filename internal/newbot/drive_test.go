package newbot_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/bfparser"
	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
)

func TestDriveSuccessToCompleted(t *testing.T) {
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-drive")
	sess, err := newbot.CreateSession(jp, prep, "op-drive", ip)
	if err != nil {
		t.Fatal(err)
	}
	askName, _ := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", "ask_name.txt"))
	askUser, _ := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", "ask_username.txt"))
	success, _ := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", "success.txt"))
	x := &newbot.ScriptedExchange{Replies: []string{string(askName), string(askUser), string(success)}}
	sink := &dialogue.MemSink{}
	if err := sess.Drive(context.Background(), x, bfparser.LocaleEN, sink); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
	if sink.LastToken == "" {
		t.Fatal("expected token delivered")
	}
	if len(x.Sent) != 3 {
		t.Fatalf("sent=%v", x.Sent)
	}
}

func TestDriveAwaitNameReusesDurableRandomIDAcrossReopen(t *testing.T) {
	// await_name BindOutbound + ResumeSend before network; reopen Must reuse Exact id.
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-r")
	s, err := newbot.CreateSession(jp, prep, "op-r", ip)
	if err != nil {
		t.Fatal(err)
	}
	askName, _ := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", "ask_name.txt"))
	askUser, _ := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", "ask_username.txt"))
	if err := s.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	if err := s.OnReply(bfparser.LocaleEN, string(askName)); err != nil {
		t.Fatal(err)
	}
	if s.Journal.Tip().State != dialogue.StateAwaitName {
		t.Fatalf("state=%s", s.Journal.Tip().State)
	}
	const wantID int64 = 42
	intent := dialogue.SendIntent{
		Peer:        "botfather",
		Message:     prep.NameExact,
		RandomID:    wantID,
		OperationID: "op-r",
		Step:        "name",
	}
	if err := s.Journal.BindOutbound(intent, s.IDs); err != nil {
		t.Fatal(err)
	}
	if err := s.Journal.ResumeSend(intent, true); err != nil {
		t.Fatal(err)
	}
	re, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	x := &newbot.ScriptedExchange{Replies: []string{string(askUser)}}
	if err := re.Drive(context.Background(), x, bfparser.LocaleEN, &dialogue.MemSink{}); err != nil {
		// May continue past username if more replies needed; name RoundTrip is enough.
		if len(x.RandomIDs) < 1 {
			t.Fatal(err)
		}
	}
	if len(x.RandomIDs) < 1 || x.RandomIDs[0] != wantID {
		t.Fatalf("await_name reminted: got %v want %d", x.RandomIDs, wantID)
	}
}

func TestDriveSendPendingReusesDurableRandomID(t *testing.T) {
	// Unresolved send resume Must reuse Exact tip.SendIntent.RandomID (Deny remint).
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-rid")
	sess, err := newbot.CreateSession(jp, prep, "op-rid", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	want := sess.Journal.Tip().SendIntent.RandomID
	if want == 0 {
		t.Fatal("expected durable random_id")
	}
	if err := sess.Journal.ResumeSend(*sess.Journal.Tip().SendIntent, true); err != nil {
		t.Fatal(err)
	}
	if !sess.Journal.Tip().SendIntent.RPCStarted {
		t.Fatal("RPCStarted required for unresolved resume path")
	}
	askName, _ := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", "ask_name.txt"))
	x := &newbot.ScriptedExchange{Replies: []string{string(askName)}}
	// Drive one RoundTrip from send_pending (then stop via exhausted replies on next).
	sink := &dialogue.MemSink{}
	_ = sess.Drive(context.Background(), x, bfparser.LocaleEN, sink)
	if len(x.RandomIDs) < 1 {
		t.Fatal("expected RoundTrip random_id")
	}
	if x.RandomIDs[0] != want {
		t.Fatalf("random_id reminted: got %d want %d", x.RandomIDs[0], want)
	}
}
