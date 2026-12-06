package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tgctl/internal/config"
)

func TestExactDotEnv_RefuseNonExactPath(t *testing.T) {
	cwd := t.TempDir()
	other := filepath.Join(cwd, "alt.env")
	if err := os.WriteFile(other, []byte("TELEGRAM_API_ID=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := config.LoadExactDotEnv(other, cwd)
	if !errors.Is(err, config.ErrDotEnvPathNotExact) {
		t.Fatalf("want dotenv_path_not_exact, got %v", err)
	}
}

func TestExactDotEnv_ExportedWins(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, config.ExactDotEnvBase)
	if err := os.WriteFile(path, []byte("TELEGRAM_API_ID=fromfile\nTELEGRAM_API_HASH=hashfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.EnvAPIID, "fromenv")
	_ = os.Unsetenv(config.EnvAPIHash) // truly unset → dotenv may fill
	if err := config.LoadExactDotEnv(path, cwd); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(config.EnvAPIID); got != "fromenv" {
		t.Fatalf("exported must win: got %q", got)
	}
	if got := os.Getenv(config.EnvAPIHash); got != "hashfile" {
		t.Fatalf("unset must fill from dotenv: got %q", got)
	}
}

func TestExactDotEnv_ExportedEmptyNotOverridden(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, config.ExactDotEnvBase)
	if err := os.WriteFile(path, []byte("TELEGRAM_API_ID=fromfile\nTELEGRAM_API_HASH=hashfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(config.EnvAPIID, "") // Explicit empty export
	_ = os.Unsetenv(config.EnvAPIHash)
	if err := config.LoadExactDotEnv(path, cwd); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(config.EnvAPIID); got != "" {
		t.Fatalf("explicit empty must not be overridden: got %q", got)
	}
	if _, ok := os.LookupEnv(config.EnvAPIID); !ok {
		t.Fatal("API_ID must remain present (empty)")
	}
	if got := os.Getenv(config.EnvAPIHash); got != "hashfile" {
		t.Fatalf("unset hash must fill: got %q", got)
	}
	creds, reason := config.BindSessionCreds()
	if reason != config.RefuseMissingAPIID {
		t.Fatalf("want missing_telegram_api_id after empty export, got %q creds=%+v", reason, creds)
	}
}

func TestExactDotEnv_WhitespaceNotPresent(t *testing.T) {
	cwd := t.TempDir()
	path := filepath.Join(cwd, config.ExactDotEnvBase)
	if err := os.WriteFile(path, []byte("TELEGRAM_API_ID=   \nTELEGRAM_API_HASH=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Unsetenv(config.EnvAPIID)
	_ = os.Unsetenv(config.EnvAPIHash)
	if err := config.LoadExactDotEnv(path, cwd); err != nil {
		t.Fatal(err)
	}
	// dotenv stores trimmed empty for id; BindSessionCreds Must refuse id.
	creds, reason := config.BindSessionCreds()
	if reason != config.RefuseMissingAPIID {
		t.Fatalf("want missing_telegram_api_id, got %q creds=%+v", reason, creds)
	}
}
