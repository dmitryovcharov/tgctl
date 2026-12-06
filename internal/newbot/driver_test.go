package newbot_test

import (
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/bfparser"
	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
)

func corpus(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "bfparser", "testdata", "botfather", "en", name)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func freshSession(t *testing.T, username string) (*newbot.Session, newbot.Prepared) {
	t.Helper()
	dir := t.TempDir()
	req := newbot.Request{
		Name:     "Demo",
		Username: username,
		Sink:     "stdout-json",
	}
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-1")
	sess, err := newbot.CreateSession(jp, prep, "op-1", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	return sess, prep
}

func TestDriverSuccessDelivers(t *testing.T) {
	sess, _ := freshSession(t, "ExampleMintBot")
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt")); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StateAwaitName {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_username.txt")); err != nil {
		t.Fatal(err)
	}
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "success.txt")); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
	sink := &dialogue.MemSink{}
	if err := sess.DeliverPending(sink, ""); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
	if sink.LastToken == "" || sink.LastUser != "examplemintbot" {
		t.Fatalf("sink=%+v", sink)
	}
}

func TestDriverOccupiedFails(t *testing.T) {
	sess, _ := freshSession(t, "Demo_bot")
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt")); err != nil {
		t.Fatal(err)
	}
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_username.txt")); err != nil {
		t.Fatal(err)
	}
	err := sess.OnReply(bfparser.LocaleEN, corpus(t, "username_occupied.txt"))
	if newbot.CodeOf(err) != newbot.CodeUsernameOccupied {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
	if sess.Journal.Tip().State != dialogue.StateFailed {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
}

func TestDriverUnexpectedUnknown(t *testing.T) {
	sess, _ := freshSession(t, "Demo_bot")
	err := sess.OnReply(bfparser.LocaleEN, corpus(t, "unexpected.txt"))
	if newbot.CodeOf(err) != newbot.CodeBotfatherUnexpected {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
	if sess.Journal.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
}

func TestDriverIdentityMismatchCode(t *testing.T) {
	sess, _ := freshSession(t, "OtherMintBot") // success corpus observes ExampleMintBot
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_username.txt"))
	err := sess.OnReply(bfparser.LocaleEN, corpus(t, "success.txt"))
	if newbot.CodeOf(err) != newbot.CodeBotIdentityMismatch {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
	if sess.Journal.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
}

func TestDriverDenyClassifyWhilePendingResult(t *testing.T) {
	sess, _ := freshSession(t, "ExampleMintBot")
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_username.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "success.txt"))
	err := sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt"))
	if newbot.CodeOf(err) != newbot.CodeUnfinished {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestDriverDenyAutoNewBotWhileUnknown(t *testing.T) {
	sess, _ := freshSession(t, "Demo_bot")
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "unexpected.txt")) // advances tip; coded err ignored
	err := sess.BeginNewBot()
	if dialogue.CodeOf(err) != dialogue.CodeDialogueUnknown {
		t.Fatalf("code=%q err=%v", dialogue.CodeOf(err), err)
	}
}

func TestDriverPendingTokenDurableAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	req := newbot.Request{Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json"}
	prep, err := newbot.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-1")
	sess, err := newbot.CreateSession(jp, prep, "op-1", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_username.txt"))
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "success.txt")); err != nil {
		t.Fatal(err)
	}
	tip := sess.Journal.Tip()
	if tip.State != dialogue.StatePendingResult {
		t.Fatalf("state=%s", tip.State)
	}
	if tip.Pending == nil || tip.Pending.Token == "" {
		t.Fatal("pending_result Must durable-store token on journal tip")
	}
	wantTok := tip.Pending.Token

	// Simulate process death: reopen without in-memory LastToken.
	reopened, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	reopened.LastToken = "" // force delivery-only from durable tip
	sink := &dialogue.MemSink{}
	if err := reopened.DeliverPending(sink, ""); err != nil {
		t.Fatal(err)
	}
	if reopened.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", reopened.Journal.Tip().State)
	}
	if sink.LastToken != wantTok {
		t.Fatalf("token=%q want %q", sink.LastToken, wantTok)
	}
	if reopened.Journal.Tip().Pending != nil {
		t.Fatal("completed tip Must clear pending after deliver")
	}
}

func TestDriverPendingWithoutDurableTokenRefused(t *testing.T) {
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{Name: "Demo", Username: "Demo_bot", Sink: "stdout-json"})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-x")
	sess, err := newbot.CreateSession(jp, prep, "op-x", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	// Advance to pending_result without Pending payload (legacy / corrupt path).
	if err := sess.Journal.Advance(dialogue.StatePendingResult, nil); err != nil {
		t.Fatal(err)
	}
	sess.LastToken = ""
	err = sess.DeliverPending(&dialogue.MemSink{}, "")
	if dialogue.CodeOf(err) != dialogue.CodePendingRequired {
		t.Fatalf("code=%q err=%v", dialogue.CodeOf(err), err)
	}
}

func TestDriverDeliverPendingIgnoresConflictingPrepUsername(t *testing.T) {
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json"})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-y")
	sess, err := newbot.CreateSession(jp, prep, "op-y", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, corpus(t, "ask_username.txt"))
	if err := sess.OnReply(bfparser.LocaleEN, corpus(t, "success.txt")); err != nil {
		t.Fatal(err)
	}
	wantUser := sess.Journal.Tip().Pending.Username
	wantTok := sess.Journal.Tip().Pending.Token

	// Reopen with a conflicting Prep username — OpenSession Must refuse.
	badPrep := prep
	badPrep.NormalizedUsername = "other_bot"
	if _, err := newbot.OpenSession(jp, ip, badPrep); newbot.CodeOf(err) != newbot.CodeResumeMismatch {
		t.Fatalf("OpenSession code=%q err=%v", newbot.CodeOf(err), err)
	}

	// Delivery with empty Prep username still uses durable pending identity.
	okPrep := prep
	okPrep.NormalizedUsername = ""
	reopened, err := newbot.OpenSession(jp, ip, okPrep)
	if err != nil {
		t.Fatal(err)
	}
	sink := &dialogue.MemSink{}
	if err := reopened.DeliverPending(sink, ""); err != nil {
		t.Fatal(err)
	}
	if sink.LastUser != wantUser || sink.LastToken != wantTok {
		t.Fatalf("sink=%+v want user=%q tok=%q", sink, wantUser, wantTok)
	}
}
