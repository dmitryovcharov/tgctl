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
	"tgctl/internal/config"
	"tgctl/internal/dialogue"
	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
	"tgctl/internal/usersession"
)

// productCWD is the package directory under sidecar/tgctl-github/internal/cli
// (stable corpus root). Captured at init before tests chdir into temps.
var productCWD string

func init() {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	productCWD = cwd
}

func mintCorpus(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(productCWD, "..", "bfparser", "testdata", "botfather", "en", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func chdirTemp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		_ = os.Chdir(productCWD)
		cli.SetTestLiveExchange(nil)
	})
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBotMintDryRunE2ENoCreds(t *testing.T) {
	_ = chdirTemp(t)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", cli.EnvLiveBotFather} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "Demo", "--username", "ExampleMintBot", "--sink", "stdout-json", "--dry-run", "--json"},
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
}

func TestBotMintDryRunE2ENoSideEffects(t *testing.T) {
	dir := chdirTemp(t)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"bot", "create", "--name", "Demo", "--username", "ExampleMintBot", "--sink", "stdout-json", "--dry-run"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".tgctl", "ops")); !os.IsNotExist(err) {
		t.Fatalf("dry-run Must not create ops root, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tgctl", "session.json")); !os.IsNotExist(err) {
		t.Fatalf("dry-run Must not create session, err=%v", err)
	}
}

func TestBotMintScriptedCompletes(t *testing.T) {
	_ = chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)

	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: []string{
			mintCorpus(t, "ask_name.txt"),
			mintCorpus(t, "ask_username.txt"),
			mintCorpus(t, "success.txt"),
		},
	})
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-mint-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw") {
		t.Fatalf("expected token on stdout-json, out=%s", out.String())
	}
}

func TestBotMintOccupiedRefused(t *testing.T) {
	_ = chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: []string{
			mintCorpus(t, "ask_name.txt"),
			mintCorpus(t, "ask_username.txt"),
			mintCorpus(t, "username_occupied.txt"),
		},
	})
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-occ-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "username_occupied" {
		t.Fatalf("env=%v", env)
	}
}

func TestBotMintDialogueUnknown(t *testing.T) {
	_ = chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: []string{"totally unexpected botfather blurb"},
	})
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-unk-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "botfather_unexpected" && env["code"] != "dialogue_unknown" {
		t.Fatalf("env=%v", env)
	}
}

func TestBotMintPendingRedeliveryNoNewBot(t *testing.T) {
	dir := chdirTemp(t)
	prep, err := newbot.Prepare(newbot.Request{
		Name: "Demo", Username: "ExampleMintBot", Sink: "stdout-json", OperationID: "op-pend-e2e",
	})
	if err != nil {
		t.Fatal(err)
	}
	opsRoot, err := newbot.OpsRootAbs(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	jp, ip := newbot.JournalPaths(opsRoot, "op-pend-e2e")
	sess, err := newbot.CreateSession(jp, prep, "op-pend-e2e", ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.BeginNewBot(); err != nil {
		t.Fatal(err)
	}
	_ = sess.OnReply(bfparser.LocaleEN, mintCorpus(t, "ask_name.txt"))
	_ = sess.OnReply(bfparser.LocaleEN, mintCorpus(t, "ask_username.txt"))
	if err := sess.OnReply(bfparser.LocaleEN, mintCorpus(t, "success.txt")); err != nil {
		t.Fatal(err)
	}
	if sess.Journal.Tip().State != dialogue.StatePendingResult {
		t.Fatalf("state=%s", sess.Journal.Tip().State)
	}

	x := &newbot.ScriptedExchange{Replies: []string{"should-not-be-consumed"}}
	cli.SetTestLiveExchange(x)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", cli.EnvLiveBotFather} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-pend-e2e",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	if len(x.Sent) != 0 {
		t.Fatalf("pending redelivery Must not RoundTrip BotFather, Sent=%v", x.Sent)
	}
	if !strings.Contains(out.String(), "1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw") {
		t.Fatalf("expected token republish, out=%s", out.String())
	}
}

func TestBotMintStdoutJSONAtLeastOnce(t *testing.T) {
	var out, errB bytes.Buffer
	s := &secretsink.StdoutJSONSink{Out: &out, Err: &errB}
	tok := "1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw"
	if err := s.Deliver("op-1", "examplemintbot", tok); err != nil {
		t.Fatal(err)
	}
	if err := s.Deliver("op-1", "examplemintbot", tok); err != nil {
		t.Fatalf("stdout-json Must allow at-least-once republish: %v", err)
	}
	if strings.Count(out.String(), tok) < 2 {
		t.Fatalf("want two token envelopes, out=%s", out.String())
	}
}

func TestBotMintLiveRequiresOptIn(t *testing.T) {
	_ = chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)
	cli.SetTestLiveExchange(nil)

	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-live-deny",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != cli.CodeLiveBotFatherRequired {
		t.Fatalf("env=%v", env)
	}
}

func TestBotMintInjectSkipsLiveOptIn(t *testing.T) {
	_ = chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)
	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: []string{
			mintCorpus(t, "ask_name.txt"),
			mintCorpus(t, "ask_username.txt"),
			mintCorpus(t, "success.txt"),
		},
	})
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-inject-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("inject Must skip live opt-in: exit=%d out=%s", code, out.String())
	}
}

func TestBotMintSessionBusy(t *testing.T) {
	// Temp under product CWD — macOS /var→/private/var breaks usersession Resolve.
	dir, err := os.MkdirTemp(productCWD, "mint-busy-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(productCWD)
		cli.SetTestLiveExchange(nil)
		_ = os.RemoveAll(dir)
	})
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "0123456789abcdef0123456789abcdef")
	t.Setenv(cli.EnvLiveBotFather, "1")
	t.Setenv(config.EnvSessionPath, config.DefaultSessionPath)
	cli.SetTestLiveExchange(nil)

	if err := os.MkdirAll(".tgctl", 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"Version": 1,
		"Data": map[string]any{
			"DC":        2,
			"Addr":      "10.0.0.1:443",
			"AuthKey":   make([]byte, 256),
			"AuthKeyID": make([]byte, 8),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.DefaultSessionPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	r, err := usersession.Resolve(config.DefaultSessionPath)
	if err != nil {
		t.Fatal(err)
	}
	held, err := usersession.AcquireSessionLock(r)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()

	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{
			"bot", "create",
			"--name", "Demo",
			"--username", "ExampleMintBot",
			"--sink", "stdout-json",
			"--operation-id", "op-busy-1",
			"--json",
		},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("out=%s err=%v", out.String(), err)
	}
	if env["code"] != usersession.RefuseBusy {
		t.Fatalf("want session_busy, env=%v", env)
	}
}
