// Package config binds process-environment Telegram credentials (fail-closed).
package config

import (
	"os"
	"strings"
)

// Env keys (SSOT — documented in .env.example).
const (
	EnvAPIID      = "TELEGRAM_API_ID"
	EnvAPIHash    = "TELEGRAM_API_HASH"
	EnvSessionPath = "TELEGRAM_SESSION_PATH"
)


// Creds holds required MTProto API credentials after successful bind.
type Creds struct {
	APIID       string
	APIHash     string
	SessionPath string
}

// Refuse reasons (Exact codes for envelope.code).
const (
	RefuseMissingCreds   = "missing_telegram_creds"
	RefuseMissingAPIID   = "missing_telegram_api_id"
	RefuseMissingAPIHash = "missing_telegram_api_hash"
)

// BindSessionCreds reads required creds from the process environment.
// Whitespace-only values are empty (Deny silent normalize to “present”).
// Session path is optional at baseline (documented default in .env.example).
func BindSessionCreds() (Creds, string) {
	id := strings.TrimSpace(os.Getenv(EnvAPIID))
	hash := strings.TrimSpace(os.Getenv(EnvAPIHash))
	session := strings.TrimSpace(os.Getenv(EnvSessionPath))

	switch {
	case id == "" && hash == "":
		return Creds{}, RefuseMissingCreds
	case id == "":
		return Creds{}, RefuseMissingAPIID
	case hash == "":
		return Creds{}, RefuseMissingAPIHash
	default:
		return Creds{APIID: id, APIHash: hash, SessionPath: session}, ""
	}
}
