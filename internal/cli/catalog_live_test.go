package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/catalog"
	"tgctl/internal/cli"
	"tgctl/internal/newbot"
)

func catalogSuccessReply(username, token string) string {
	return "Done! Congratulations on your new bot. You will find it at t.me/" + username +
		". You can now add a description.\n\nUse this token to access the HTTP API:\n" +
		token + "\n\nKeep your token secure and store it safely.\n"
}

func catalogScriptedReplies(t *testing.T, usernames []string, tokens []string) []string {
	t.Helper()
	out := make([]string, 0, len(usernames)*3)
	for i, u := range usernames {
		out = append(out,
			mintCorpus(t, "ask_name.txt"),
			mintCorpus(t, "ask_username.txt"),
			catalogSuccessReply(u, tokens[i]),
		)
	}
	return out
}

func TestCatalogLiveScriptedSequential(t *testing.T) {
	dir := chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)

	users := []string{"AlphaCatBot", "BetaCatBot"}
	tokens := []string{
		"1111111111:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa",
		"2222222222:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsab",
	}
	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: catalogScriptedReplies(t, users, tokens),
	})
	path := writeCatalog(t, dir, "two.json", `{"bots":[
		{"name":"A","username":"AlphaCatBot","sink":"stdout-json"},
		{"name":"B","username":"BetaCatBot","sink":"stdout-json"}
	]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != "catalog_completed" {
		t.Fatalf("env=%v", env)
	}
	data, _ := env["data"].(map[string]any)
	if data == nil {
		t.Fatalf("missing data: %v", env)
	}
	rows, _ := data["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows=%v", rows)
	}
	for i, raw := range rows {
		row, _ := raw.(map[string]any)
		if row["status"] != "created" {
			t.Fatalf("row[%d]=%v", i, row)
		}
		if row["token"] == "" {
			t.Fatalf("row[%d] missing token", i)
		}
	}
	execID, _ := data["catalog_execution_id"].(string)
	if execID == "" {
		t.Fatal("missing catalog_execution_id")
	}
	tipPath := filepath.Join(dir, ".tgctl", "catalog", execID, "tip.json")
	raw, err := os.ReadFile(tipPath)
	if err != nil {
		t.Fatal(err)
	}
	var tip catalog.TipFile
	if err := json.Unmarshal(raw, &tip); err != nil {
		t.Fatal(err)
	}
	if tip.Status != catalog.StatusCompleted {
		t.Fatalf("tip status=%s", tip.Status)
	}
}

func TestCatalogLiveRequiresOptInWithoutInject(t *testing.T) {
	dir := chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)
	cli.SetTestLiveExchange(nil)

	path := writeCatalog(t, dir, "one.json", `{"bots":[
		{"name":"A","username":"ExampleMintBot","sink":"stdout-json"}
	]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--json"},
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
		t.Fatalf("env=%v (Deny catalog_run_not_implemented stub)", env)
	}
}

func TestCatalogLiveResumeSkipsCompletedRow(t *testing.T) {
	dir := chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)

	body := `{"bots":[
		{"name":"A","username":"AlphaCatBot","sink":"stdout-json"},
		{"name":"B","username":"BetaCatBot","sink":"stdout-json"}
	]}`
	path := writeCatalog(t, dir, "two.json", body)
	cf, err := catalog.LoadJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	prep, err := catalog.Preflight(cf, "")
	if err != nil {
		t.Fatal(err)
	}
	// Seed unfinished tip with row0 already created in this execution_id
	// (skipped Only when completed in the same catalog_execution_id).
	store, err := catalog.OpenDirStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	tip, err := store.BeginOrResume(prep, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MarkRow(tip, 0, "op-seed-0", "created"); err != nil {
		t.Fatal(err)
	}

	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: catalogScriptedReplies(t,
			[]string{"BetaCatBot"},
			[]string{"2222222222:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsab"},
		),
	})
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	data, _ := env["data"].(map[string]any)
	if data["catalog_execution_id"] != tip.ID {
		t.Fatalf("expected resume of seeded tip %s, data=%v", tip.ID, data)
	}
	rows, _ := data["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows=%v", rows)
	}
	r0, _ := rows[0].(map[string]any)
	r1, _ := rows[1].(map[string]any)
	if r0["status"] != "skipped" || r0["operation_id"] != "op-seed-0" {
		t.Fatalf("row0=%v", r0)
	}
	if r1["status"] != "created" {
		t.Fatalf("row1=%v", r1)
	}
}

func TestCatalogLiveFileSinkSequential(t *testing.T) {
	dir := chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)

	sinkDir := filepath.Join(dir, "sinks")
	if err := os.MkdirAll(sinkDir, 0o700); err != nil {
		t.Fatal(err)
	}
	users := []string{"AlphaCatBot", "BetaCatBot"}
	tokens := []string{
		"1111111111:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa",
		"2222222222:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsab",
	}
	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: catalogScriptedReplies(t, users, tokens),
	})
	path := writeCatalog(t, dir, "files.json", fmtCatalogFiles(sinkDir))
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	for i, name := range []string{"AlphaCatBot.json", "BetaCatBot.json"} {
		p := filepath.Join(sinkDir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("sink %s: %v", name, err)
		}
		if !bytes.Contains(raw, []byte(tokens[i])) {
			t.Fatalf("sink %s missing token: %s", name, raw)
		}
	}
}

func fmtCatalogFiles(sinkDir string) string {
	return `{"bots":[
		{"name":"A","username":"AlphaCatBot","sink":"file:` + filepath.Join(sinkDir, "AlphaCatBot.json") + `"},
		{"name":"B","username":"BetaCatBot","sink":"file:` + filepath.Join(sinkDir, "BetaCatBot.json") + `"}
	]}`
}

type catalogShortOut struct{}

func (catalogShortOut) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return 1, nil
}

func TestCatalogLivePublishShortWriteLeavesUnfinished(t *testing.T) {
	dir := chdirTemp(t)
	t.Setenv("TELEGRAM_API_ID", "1")
	t.Setenv("TELEGRAM_API_HASH", "hash")
	_ = os.Unsetenv(cli.EnvLiveBotFather)

	users := []string{"AlphaCatBot"}
	tokens := []string{"1111111111:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaa"}
	cli.SetTestLiveExchange(&newbot.ScriptedExchange{
		Replies: catalogScriptedReplies(t, users, tokens),
	})
	path := writeCatalog(t, dir, "one.json", `{"bots":[
		{"name":"A","username":"AlphaCatBot","sink":"stdout-json"}
	]}`)
	var errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--json"},
		cli.Streams{Out: catalogShortOut{}, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d err=%s", code, errBuf.String())
	}
	// Tip Must remain unfinished (Deny complete-before-publish).
	ents, err := os.ReadDir(filepath.Join(dir, ".tgctl", "catalog"))
	if err != nil {
		t.Fatal(err)
	}
	foundUnfinished := false
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, ".tgctl", "catalog", e.Name(), "tip.json"))
		if err != nil {
			t.Fatal(err)
		}
		var tip catalog.TipFile
		if err := json.Unmarshal(raw, &tip); err != nil {
			t.Fatal(err)
		}
		if tip.Status == catalog.StatusCompleted {
			t.Fatalf("tip completed despite publish fail: %+v", tip)
		}
		if tip.Publication == catalog.PublicationAttempted && len(tip.AggregateDraft) > 0 {
			foundUnfinished = true
		}
	}
	if !foundUnfinished {
		t.Fatal("expected unfinished tip with publication_attempted + durable draft")
	}
}
