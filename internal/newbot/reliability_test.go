package newbot_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/bfparser"
	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
)

func loadBF(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "bfparser", "testdata", "botfather", "en", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReliabilityBeforeSendCancelNoMint(t *testing.T) {
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-before")
	sess, err := newbot.CreateSession(jp, prep, "op-before", ip)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	x := &newbot.ScriptedExchange{Replies: []string{loadBF(t, "ask_name.txt")}}
	err = sess.Drive(ctx, x, bfparser.LocaleEN, &dialogue.MemSink{})
	if err == nil {
		t.Fatal("expected cancel error")
	}
	if len(x.Sent) != 0 {
		t.Fatalf("before-send cancel Must not mint/send: Sent=%v", x.Sent)
	}
	if tip := sess.Journal.Tip().State; tip == dialogue.StateCompleted || tip == dialogue.StatePendingResult {
		t.Fatalf("unexpected terminal mint state %s", tip)
	}
}

func TestReliabilityLostReplyNoRemint(t *testing.T) {
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-lost")
	sess, err := newbot.CreateSession(jp, prep, "op-lost", ip)
	if err != nil {
		t.Fatal(err)
	}
	lost := &newbot.LostReplyExchange{}
	err = sess.Drive(context.Background(), lost, bfparser.LocaleEN, &dialogue.MemSink{})
	if err == nil {
		t.Fatal("expected lost-reply error")
	}
	if len(lost.Accepted) != 1 {
		t.Fatalf("want one external accept, got %#v", lost.Accepted)
	}
	if sess.Journal.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("state=%s want dialogue_unknown", sess.Journal.Tip().State)
	}
	lost2 := &newbot.LostReplyExchange{}
	re, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	_ = re.Drive(context.Background(), lost2, bfparser.LocaleEN, &dialogue.MemSink{})
	if len(lost2.Accepted) != 0 {
		t.Fatalf("remint on unknown: Accepted=%v", lost2.Accepted)
	}
	if re.Journal.Tip().State != dialogue.StateDialogueUnknown {
		t.Fatalf("reopen state=%s", re.Journal.Tip().State)
	}
}

func TestReliabilityPendingResultCancelNoRemint(t *testing.T) {
	// Must 2: after durable pending_result, resume Must not remint (delivery only).
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-pend")
	sess, err := newbot.CreateSession(jp, prep, "op-pend", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	_ = sess.OnReply(bfparser.LocaleEN, loadBF(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, loadBF(t, "ask_username.txt"))
	if err := sess.OnReply(bfparser.LocaleEN, loadBF(t, "success.txt")); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("state=%s want pending_result", sess.Journal.Tip().State)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	x := &newbot.ScriptedExchange{}
	re, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	_ = re.Drive(ctx, x, bfparser.LocaleEN, &dialogue.MemSink{})
	if len(x.Sent) != 0 {
		t.Fatalf("pending resume reminted: Sent=%v", x.Sent)
	}
	if re.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("cancel Must not undo pending_result; state=%s", re.Journal.Tip().State)
	}
	// Delivery-only recovery after cancel.
	if err := re.DeliverPending(&dialogue.MemSink{}, ""); err != nil {
		t.Fatal(err)
	}
	if re.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", re.Journal.Tip().State)
	}
}

func TestReliabilityCompletedNoRemint(t *testing.T) {
	dir := t.TempDir()
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json",
	})
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(dir, "op-done")
	sess, err := newbot.CreateSession(jp, prep, "op-done", ip)
	if err != nil {
		t.Fatal(err)
	}
	x := &newbot.ScriptedExchange{Replies: []string{
		loadBF(t, "ask_name.txt"),
		loadBF(t, "ask_username.txt"),
		loadBF(t, "success.txt"),
	}}
	if err := sess.Drive(context.Background(), x, bfparser.LocaleEN, &dialogue.MemSink{}); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StateCompleted {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}
	x2 := &newbot.ScriptedExchange{Replies: []string{loadBF(t, "ask_name.txt")}}
	re, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		t.Fatal(err)
	}
	if err := re.Drive(context.Background(), x2, bfparser.LocaleEN, &dialogue.MemSink{}); err != nil {
		t.Fatal(err)
	}
	if len(x2.Sent) != 0 {
		t.Fatalf("completed remint Sent=%v", x2.Sent)
	}
}

func TestReliabilitySinkPublishIdentity(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "tok.json")
	fs := &secretsink.FileSink{Path: dest}
	token := "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcd"
	if err := fs.Deliver("op-id", "ExampleMintBot", token); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	raw2, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	sum2 := sha256.Sum256(raw2)
	if hex.EncodeToString(sum2[:]) != digest {
		t.Fatal("dest identity changed")
	}
	stale := []byte(`{"schema_version":1}`)
	sumStale := sha256.Sum256(stale)
	if hex.EncodeToString(sumStale[:]) == digest {
		t.Fatal("stale digest collided with publish")
	}
}
