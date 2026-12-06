package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tgctl/internal/bfparser"
	"tgctl/internal/cli"
	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
)

func TestBotCreateDryRunBareNoFlags(t *testing.T) {
	// Must 4 / Closed baseline: bare --dry-run (no mint flags) validates empty
	// mint surface then plans (Deny skipping local validation).
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "dry_run_plan" {
		t.Fatalf("env=%v", env)
	}
	msg, _ := env["message"].(string)
	if !strings.Contains(msg, "validate_bare_empty") {
		t.Fatalf("bare dry-run Must run local validation step, got %q", msg)
	}
}

func TestBotCreateDryRunNoCreds(t *testing.T) {
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "Demo", "--username", "Demo_bot", "--sink", "stdout-json", "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "dry_run_plan" {
		t.Fatalf("env=%v", env)
	}
	msg, _ := env["message"].(string)
	if !strings.Contains(msg, "action=create_new") {
		t.Fatalf("message=%q", msg)
	}
}

func TestBotCreateDryRunInvalidUsername(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "Demo", "--username", "nbot", "--sink", "stdout-json", "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "username_invalid" {
		t.Fatalf("env=%v", env)
	}
}

func TestBotCreateDryRunNoDurableMutate(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "Demo", "--username", "Demo_bot", "--sink", "stdout-json", "--dry-run"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		// Deny creating journal/session/ops artifacts under cwd.
		name := e.Name()
		if name == "ops" || name == ".tgctl" || strings.Contains(name, "journal") || strings.Contains(name, "session") {
			t.Fatalf("dry-run created durable path %q", name)
		}
	}
	_ = filepath.Join // keep import useful if extended
}

func TestBotCreateLiveDurableResumeAcrossInvocations(t *testing.T) {
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"bot", "create",
		"--name", "Alpha",
		"--username", "alpha_bot",
		"--sink", "stdout-json",
		"--operation-id", "op-123",
		"--json",
	}
	var out1, err1 bytes.Buffer
	code1 := cli.ExecuteExit(args, cli.Streams{Out: &out1, Err: &err1})
	if code1 != 2 {
		t.Fatalf("first exit=%d out=%s", code1, out1.String())
	}
	// Durable idle persisted before missing creds.
	if _, err := os.Stat(filepath.Join(dir, ".tgctl", "ops", "op-123", "journal.ndjson")); err != nil {
		t.Fatalf("expected durable journal: %v", err)
	}
	var out2, err2 bytes.Buffer
	code2 := cli.ExecuteExit(args, cli.Streams{Out: &out2, Err: &err2})
	if code2 != 2 {
		t.Fatalf("second exit=%d out=%s", code2, out2.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out2.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	// Known id + matching args → resume path (not a second create); still no creds.
	if env["code"] == "operation_id_reuse" {
		t.Fatalf("unfinished known id Must resume, not reuse-deny: %v", env)
	}
	// Mismatch args against same id → resume_mismatch
	var out3, err3 bytes.Buffer
	code3 := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "Other", "--username", "alpha_bot", "--sink", "stdout-json", "--operation-id", "op-123", "--json"},
		cli.Streams{Out: &out3, Err: &err3},
	)
	if code3 != 2 {
		t.Fatalf("mismatch exit=%d out=%s", code3, out3.String())
	}
	if err := json.Unmarshal(out3.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "resume_mismatch" {
		t.Fatalf("env=%v", env)
	}
}

func TestBotCreateLiveCompletesPendingDelivery(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	corp := filepath.Join(cwd, "..", "bfparser", "testdata", "botfather", "en")
	askName, err := os.ReadFile(filepath.Join(corp, "ask_name.txt"))
	if err != nil {
		t.Fatal(err)
	}
	askUser, err := os.ReadFile(filepath.Join(corp, "ask_username.txt"))
	if err != nil {
		t.Fatal(err)
	}
	success, err := os.ReadFile(filepath.Join(corp, "success.txt"))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	t.Cleanup(func() {
		_ = os.Chdir(cwd)
		cli.SetTestLiveExchange(nil)
	})
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")

	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: []string{string(askName), string(askUser), string(success)},
	})

	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-live-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout=%s err=%v", out.String(), err)
	}
	if env["status"] != "success" {
		t.Fatalf("env=%v", env)
	}
	data, _ := env["data"].(map[string]any)
	if data["token"] == nil || data["operation_id"] != "op-live-1" {
		t.Fatalf("data=%v", data)
	}
}

func TestBotCreatePendingDeliveryWithoutTelegramCreds(t *testing.T) {
	// Delivery-only pending_result Must complete with sink alone (Deny Telegram gate).
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}

	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json", OperationID: "op-pend-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	opsRoot, err := newbot.OpsRootAbs(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(opsRoot, "op-pend-1")
	sess, err := newbot.CreateSession(jp, prep, "op-pend-1", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	corp := filepath.Join(cwd, "..", "bfparser", "testdata", "botfather", "en")
	askName, _ := os.ReadFile(filepath.Join(corp, "ask_name.txt"))
	askUser, _ := os.ReadFile(filepath.Join(corp, "ask_username.txt"))
	success, _ := os.ReadFile(filepath.Join(corp, "success.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, string(askName))
	_ = sess.OnReply(bfparser.LocaleEN, string(askUser))
	if err := sess.OnReply(bfparser.LocaleEN, string(success)); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}

	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-pend-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout=%s err=%v", out.String(), err)
	}
	if env["status"] != "success" {
		t.Fatalf("env=%v", env)
	}
}

func TestBotCreateOperationIDWhitespaceRefused(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "X", "--username", "Demo_bot", "--sink", "stdout-json", "--operation-id", " op ", "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "operation_id_invalid" {
		t.Fatalf("env=%v", env)
	}
}
