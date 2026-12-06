package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tgctl/internal/catalog"
	"tgctl/internal/cli"
)

func writeCatalog(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCatalogBareDryRunRefused(t *testing.T) {
	_ = chdirTemp(t)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != catalog.CodeInvalidArgs {
		t.Fatalf("env=%v (Deny dry_run_plan when preflight never ran)", env)
	}
}

func TestCatalogDryRunNoCredsPlan(t *testing.T) {
	dir := chdirTemp(t)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	path := writeCatalog(t, dir, "ok.json", `{"bots":[
		{"name":"A","username":"Alpha_bot","sink":"stdout-json"},
		{"name":"B","username":"Beta_bot","sink":"stdout-json"}
	]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != catalog.CodeDryRunPlan {
		t.Fatalf("env=%v", env)
	}
	msg, _ := env["message"].(string)
	if !strings.Contains(msg, "fingerprint=") {
		t.Fatalf("message=%q", msg)
	}
}

func TestCatalogDryRunNoDurableMutate(t *testing.T) {
	dir := chdirTemp(t)
	path := writeCatalog(t, dir, "ok.json", `{"bots":[{"name":"A","username":"Alpha_bot","sink":"stdout-json"}]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--dry-run", "--json"},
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
		if e.Name() == "ok.json" {
			continue
		}
		if strings.HasPrefix(e.Name(), ".tgctl") {
			t.Fatalf("dry-run created durable path %q", e.Name())
		}
	}
}

func TestCatalogXorMixRefused(t *testing.T) {
	dir := chdirTemp(t)
	path := writeCatalog(t, dir, "xor.json", `{"bots":[{"name":"A","username":"Alpha_bot","sink":"stdout-json"}]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--sink-template", "file:/tmp/{u}.json", "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	_ = json.Unmarshal(out.Bytes(), &env)
	if env["code"] != catalog.CodeSinkXor {
		t.Fatalf("env=%v", env)
	}
}

func TestCatalogMissingSinkRefused(t *testing.T) {
	dir := chdirTemp(t)
	path := writeCatalog(t, dir, "miss.json", `{"bots":[{"name":"A","username":"Alpha_bot"}]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	_ = json.Unmarshal(out.Bytes(), &env)
	if env["code"] != catalog.CodeMissingSink {
		t.Fatalf("env=%v", env)
	}
}

func TestCatalogInvalidJSONRefused(t *testing.T) {
	dir := chdirTemp(t)
	path := writeCatalog(t, dir, "bad.json", `{`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s (Deny stub-allow)", code, out.String())
	}
	var env map[string]any
	_ = json.Unmarshal(out.Bytes(), &env)
	if env["code"] != catalog.CodeInvalidArgs {
		t.Fatalf("env=%v", env)
	}
}

func TestCatalogUsernameInvalidRefused(t *testing.T) {
	dir := chdirTemp(t)
	path := writeCatalog(t, dir, "badu.json", `{"bots":[{"name":"A","username":"x","sink":"stdout-json"}]}`)
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"catalog", "run", path, "--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	var env map[string]any
	_ = json.Unmarshal(out.Bytes(), &env)
	if env["code"] != "username_invalid" {
		t.Fatalf("env=%v", env)
	}
}

func TestCatalogProductBuilds(t *testing.T) {
	// Covered via fixtures.bot_mint_catalog.test_must + go test ./...
}
