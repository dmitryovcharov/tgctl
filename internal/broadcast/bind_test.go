package broadcast_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/broadcast"
	"tgctl/internal/catalog"
)

func seedTip(t *testing.T, cwd, id, username, token string, status catalog.ExecutionStatus) {
	t.Helper()
	dir := filepath.Join(cwd, ".tgctl", "catalog", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pub := catalog.PublicationDone
	if status != catalog.StatusCompleted {
		pub = catalog.PublicationPending
	}
	tip := catalog.TipFile{
		ID:                id,
		Fingerprint:       "fp-broadcast-bind",
		SinkPlan:          []string{"stdout-json"},
		Usernames:         []string{username},
		Status:            status,
		PriorExecutionIDs: []string{},
		RowRecords:        []catalog.RowRecord{},
		RowOps:            map[string]string{"0": "op-1"},
		RowStatus:         map[string]string{"0": "created"},
		Publication:       pub,
		BotTokens:         map[string]string{username: token},
	}
	raw, err := json.Marshal(tip)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tip.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func seedCompletedTip(t *testing.T, cwd, id, username, token string) {
	t.Helper()
	seedTip(t, cwd, id, username, token, catalog.StatusCompleted)
}

func TestResolveCatalogTokenUnboundToken(t *testing.T) {
	dir := t.TempDir()
	_, _, err := broadcast.ResolveCatalogToken(dir, broadcast.BindRequest{
		Token: validToken,
		Bot:   "AlphaCatBot",
	})
	if broadcast.CodeOf(err) != broadcast.CodeCatalogTokenUnbound {
		t.Fatalf("code=%q err=%v", broadcast.CodeOf(err), err)
	}
}

func TestResolveCatalogTokenMissingExecution(t *testing.T) {
	dir := t.TempDir()
	_, _, err := broadcast.ResolveCatalogToken(dir, broadcast.BindRequest{
		Bot: "AlphaCatBot",
	})
	if broadcast.CodeOf(err) != broadcast.CodeMissingCatalogExecution {
		t.Fatalf("code=%q", broadcast.CodeOf(err))
	}
}

func TestResolveCatalogTokenOK(t *testing.T) {
	dir := t.TempDir()
	seedCompletedTip(t, dir, "cat-bind-1", "AlphaCatBot", validToken)
	tok, id, err := broadcast.ResolveCatalogToken(dir, broadcast.BindRequest{
		CatalogExecutionID: "cat-bind-1",
		Bot:                "AlphaCatBot",
	})
	if err != nil {
		t.Fatal(err)
	}
	if tok != validToken || id != "cat-bind-1" {
		t.Fatalf("tok/id=%q/%q", tok, id)
	}
}

func TestResolveCatalogTokenMismatch(t *testing.T) {
	dir := t.TempDir()
	seedCompletedTip(t, dir, "cat-bind-2", "AlphaCatBot", validToken)
	_, _, err := broadcast.ResolveCatalogToken(dir, broadcast.BindRequest{
		CatalogExecutionID: "cat-bind-2",
		Bot:                "AlphaCatBot",
		Token:              "9999999999:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa",
	})
	if broadcast.CodeOf(err) != broadcast.CodeCatalogTokenMismatch {
		t.Fatalf("code=%q", broadcast.CodeOf(err))
	}
}

func TestResolveCatalogTokenUnknownBot(t *testing.T) {
	dir := t.TempDir()
	seedCompletedTip(t, dir, "cat-bind-3", "AlphaCatBot", validToken)
	_, _, err := broadcast.ResolveCatalogToken(dir, broadcast.BindRequest{
		CatalogExecutionID: "cat-bind-3",
		Bot:                "OtherBot",
	})
	if broadcast.CodeOf(err) != broadcast.CodeCatalogBotUnknown {
		t.Fatalf("code=%q", broadcast.CodeOf(err))
	}
}

func TestResolveCatalogTokenNonClosedRefused(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		id string
		st catalog.ExecutionStatus
	}{
		{"cat-unfinished", catalog.StatusUnfinished},
		{"cat-dialogue-unknown", catalog.StatusDialogueUnknown},
		{"cat-failed", catalog.StatusFailed},
	}
	for _, tc := range cases {
		seedTip(t, dir, tc.id, "AlphaCatBot", validToken, tc.st)
		_, _, err := broadcast.ResolveCatalogToken(dir, broadcast.BindRequest{
			CatalogExecutionID: tc.id,
			Bot:                "AlphaCatBot",
		})
		if broadcast.CodeOf(err) != broadcast.CodeCatalogExecutionNotClosed {
			t.Fatalf("status=%s code=%q err=%v", tc.st, broadcast.CodeOf(err), err)
		}
	}
}

func TestMarkCompletedPromotesBotTokens(t *testing.T) {
	dir := t.TempDir()
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	tip := &catalog.TipFile{
		ID:                "cat-promote",
		Fingerprint:       "fp",
		SinkPlan:          []string{"stdout-json"},
		Usernames:         []string{"AlphaCatBot"},
		Status:            catalog.StatusUnfinished,
		PriorExecutionIDs: []string{},
		RowRecords:        []catalog.RowRecord{},
		RowOps:            map[string]string{"0": "op-1"},
		RowStatus:         map[string]string{"0": "created"},
		Publication:       catalog.PublicationDone,
		AggregateDraft: []catalog.AggregateRow{{
			Index: 0, Username: "AlphaCatBot", Token: validToken, Status: "created", SinkKind: "stdout-json",
		}},
	}
	raw, _ := json.Marshal(tip)
	tipDir := filepath.Join(dir, ".tgctl", "catalog", tip.ID)
	_ = os.MkdirAll(tipDir, 0o700)
	_ = os.WriteFile(filepath.Join(tipDir, "tip.json"), raw, 0o600)
	loaded, err := store.LoadTip(tip.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MarkCompleted(loaded); err != nil {
		t.Fatal(err)
	}
	again, err := store.LoadTip(tip.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.BotTokens["AlphaCatBot"] != validToken {
		t.Fatalf("BotTokens=%v", again.BotTokens)
	}
	if len(again.AggregateDraft) != 0 {
		t.Fatalf("draft=%v", again.AggregateDraft)
	}
}
