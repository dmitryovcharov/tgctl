package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tgctl/internal/broadcast"
	"tgctl/internal/catalog"
	"tgctl/internal/cli"
)

const broadcastToken = "1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa"

func seedBroadcastCatalog(t *testing.T, cwd, id, bot, token string) {
	t.Helper()
	dir := filepath.Join(cwd, ".tgctl", "catalog", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tip := catalog.TipFile{
		ID: id, Fingerprint: "fp-bc", SinkPlan: []string{"stdout-json"},
		Usernames: []string{bot}, Status: catalog.StatusCompleted,
		PriorExecutionIDs: []string{}, RowRecords: []catalog.RowRecord{},
		RowOps: map[string]string{"0": "op-1"}, RowStatus: map[string]string{"0": "created"},
		Publication: catalog.PublicationDone,
		BotTokens:   map[string]string{bot: token},
	}
	raw, err := json.Marshal(tip)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tip.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBroadcastUnboundTokenRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--token", broadcastToken, "--dest", "1", "--text", "hi", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeCatalogTokenUnbound)
}

func TestBroadcastMissingCatalogExecutionRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--dest", "1", "--text", "hi", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeMissingCatalogExecution)
}

func TestBroadcastMissingCatalogBotRefused(t *testing.T) {
	dir := chdirTemp(t)
	seedBroadcastCatalog(t, dir, "cat-1", "AlphaCatBot", broadcastToken)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--catalog-execution-id", "cat-1", "--dest", "1", "--text", "hi", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeMissingCatalogBot)
}

func TestBroadcastMissingDestRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--catalog-execution-id", "x", "--bot", "AlphaCatBot", "--text", "hi", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d", code)
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeMissingDest)
}

func TestBroadcastInvalidDestRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--catalog-execution-id", "x", "--bot", "AlphaCatBot", "--dest", "bad dest", "--text", "hi", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d", code)
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeDestInvalid)
}

func TestBroadcastShortUsernameRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--catalog-execution-id", "x", "--bot", "AlphaCatBot", "--dest", "@abcd", "--text", "x", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeDestInvalid)
}

func TestBroadcastPartialDestRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"broadcast", "send",
			"--catalog-execution-id", "x", "--bot", "AlphaCatBot",
			"--dest", "1001", "--dest", "not ok", "--text", "hi", "--dry-run", "--json",
		},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeDestInvalid)
}

func TestBroadcastMissingTextRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--catalog-execution-id", "x", "--bot", "AlphaCatBot", "--dest", "1", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d", code)
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeMissingText)
}

func TestBroadcastEmptyTextRefused(t *testing.T) {
	_ = chdirTemp(t)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"broadcast", "send", "--catalog-execution-id", "x", "--bot", "AlphaCatBot", "--dest", "1", "--text", "  ", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d", code)
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeMissingText)
}

func TestBroadcastDryRunPlanNoBotAPI(t *testing.T) {
	dir := chdirTemp(t)
	seedBroadcastCatalog(t, dir, "cat-dry", "AlphaCatBot", broadcastToken)
	broadcast.ResetSenderCallCount()
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"broadcast", "send",
			"--catalog-execution-id", "cat-dry",
			"--bot", "AlphaCatBot",
			"--dest", "1001",
			"--dest", "@AlphaChat",
			"--text", "hello",
			"--dry-run", "--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	if broadcast.SenderCallCount.Load() != 0 {
		t.Fatalf("dry-run invoked Bot API probe count=%d", broadcast.SenderCallCount.Load())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != broadcast.CodeDryRunPlan {
		t.Fatalf("env=%v", env)
	}
	msg, _ := env["message"].(string)
	if strings.Contains(msg, broadcastToken) {
		t.Fatal("token leaked into dry-run message")
	}
}

func TestBroadcastLiveNotImplemented(t *testing.T) {
	dir := chdirTemp(t)
	seedBroadcastCatalog(t, dir, "cat-live", "AlphaCatBot", broadcastToken)
	broadcast.ResetSenderCallCount()
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"broadcast", "send",
			"--catalog-execution-id", "cat-live",
			"--bot", "AlphaCatBot",
			"--dest", "1001",
			"--text", "hello",
			"--json",
		},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeNotImplemented)
}

func TestBroadcastNonClosedCatalogRefused(t *testing.T) {
	dir := chdirTemp(t)
	// Pending/unfinished tip with token Must not authorize broadcast.
	tipDir := filepath.Join(dir, ".tgctl", "catalog", "cat-pending")
	if err := os.MkdirAll(tipDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tip := catalog.TipFile{
		ID: "cat-pending", Fingerprint: "fp", SinkPlan: []string{"stdout-json"},
		Usernames: []string{"AlphaCatBot"}, Status: catalog.StatusUnfinished,
		PriorExecutionIDs: []string{}, RowRecords: []catalog.RowRecord{},
		RowOps: map[string]string{"0": "op-1"}, RowStatus: map[string]string{"0": "created"},
		Publication: catalog.PublicationPending,
		BotTokens:   map[string]string{"AlphaCatBot": broadcastToken},
	}
	raw, _ := json.Marshal(tip)
	if err := os.WriteFile(filepath.Join(tipDir, "tip.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"broadcast", "send",
			"--catalog-execution-id", "cat-pending",
			"--bot", "AlphaCatBot",
			"--dest", "1001",
			"--text", "hello",
			"--dry-run", "--json",
		},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeCatalogExecutionNotClosed)
}

func TestBroadcastCatalogBoundTokenMismatchRefused(t *testing.T) {
	dir := chdirTemp(t)
	seedBroadcastCatalog(t, dir, "cat-mis", "AlphaCatBot", broadcastToken)
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"broadcast", "send",
			"--catalog-execution-id", "cat-mis",
			"--bot", "AlphaCatBot",
			"--token", "9999999999:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa",
			"--dest", "1001",
			"--text", "hello",
			"--dry-run", "--json",
		},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertEnvCode(t, out.Bytes(), broadcast.CodeCatalogTokenMismatch)
}

func TestBroadcastSubcommandPresent(t *testing.T) {
	root := cli.NewRoot()
	found := false
	for _, c := range root.Commands() {
		if c.Name() == "broadcast" {
			found = true
			hasSend := false
			for _, sub := range c.Commands() {
				if sub.Name() == "send" {
					hasSend = true
				}
			}
			if !hasSend {
				t.Fatal("broadcast missing send child")
			}
		}
	}
	if !found {
		t.Fatal("root missing Explicit broadcast command")
	}
}

func TestBroadcastNotUnderCatalogRun(t *testing.T) {
	root := cli.NewRoot()
	for _, c := range root.Commands() {
		if c.Name() != "catalog" {
			continue
		}
		for _, sub := range c.Commands() {
			if sub.Name() == "broadcast" {
				t.Fatal("broadcast folded under catalog")
			}
			if sub.Name() == "run" {
				for _, flag := range []string{"token", "dest", "text"} {
					if sub.Flags().Lookup(flag) != nil {
						t.Fatalf("catalog run exposes broadcast flag --%s", flag)
					}
				}
			}
		}
	}
}

func assertEnvCode(t *testing.T, raw []byte, want string) {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("json: %v raw=%s", err, raw)
	}
	if env["code"] != want {
		t.Fatalf("code=%v want=%s env=%v", env["code"], want, env)
	}
}
