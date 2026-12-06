package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExactDotEnvBase is the only basename allowed for optional dotenv load.
// Search path is Exact: filepath.Join(cwd, ExactDotEnvBase) — Deny parent walk,
// $HOME, or alternate names.
const ExactDotEnvBase = ".env"

// ErrDotEnvPathNotExact is returned when callers pass a non-Exact dotenv path.
var ErrDotEnvPathNotExact = errors.New("dotenv_path_not_exact")

// ExactDotEnvPath returns the Absolute Exact dotenv path for cwd (usually process CWD).
func ExactDotEnvPath(cwd string) (string, error) {
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	return filepath.Join(abs, ExactDotEnvBase), nil
}

// AssertExactDotEnvPath refuses any path that is not Exactly cwd/.env.
func AssertExactDotEnvPath(path, cwd string) error {
	want, err := ExactDotEnvPath(cwd)
	if err != nil {
		return err
	}
	got, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%w: got=%s want=%s", ErrDotEnvPathNotExact, got, want)
	}
	return nil
}

// LoadExactDotEnv loads KEY=VALUE pairs from Exact cwd/.env into the process
// environment for keys that are currently **unset**. Explicitly exported env
// (including empty / whitespace-only) Must take precedence — use LookupEnv,
// Deny treating present-empty as unset and overwriting from `.env`.
//
// Missing file is a no-op (May load). Non-Exact path → ErrDotEnvPathNotExact.
func LoadExactDotEnv(path, cwd string) error {
	if err := AssertExactDotEnvPath(path, cwd); err != nil {
		return err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if key == "" {
			continue
		}
		if _, present := os.LookupEnv(key); present {
			continue // Explicit export (even "") wins — Deny dotenv override
		}
		if err := os.Setenv(key, val); err != nil {
			return err
		}
	}
	return sc.Err()
}
