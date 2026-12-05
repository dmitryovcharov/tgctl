// Package envelope is the shared CLI result SSOT for tgctl.
package envelope

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Status is the closed set of envelope statuses.
type Status string

const (
	StatusSuccess Status = "success"
	StatusFailed  Status = "failed"
	StatusRefused Status = "refused"
)

// Exit codes mapped from status (baseline SSOT; later features extend docs).
const (
	ExitSuccess = 0
	ExitFailed  = 1
	ExitRefused = 2
)

// Envelope is the machine-readable CLI result shape.
// Secrets (bot tokens, API hashes) Must never appear in Message or error strings.
type Envelope struct {
	Status    Status          `json:"status"`
	Code      string          `json:"code"`
	Message   string          `json:"message"`
	Retryable bool            `json:"retryable"`
	Data      json.RawMessage `json:"data"`
}

var (
	ErrInvalidStatus    = errors.New("invalid_envelope_status")
	ErrTokenInMessage   = errors.New("token_in_message")
	ErrTokenInError     = errors.New("token_in_error_surface")
	ErrUnknownField     = errors.New("unknown_envelope_field")
	ErrInvalidFieldType = errors.New("invalid_envelope_field_type")
	ErrMissingField     = errors.New("missing_envelope_field")
	ErrDuplicateField   = errors.New("duplicate_envelope_field")
)

// Exact key set — unknown keys → shape fail.
var envelopeKeys = map[string]struct{}{
	"status": {}, "code": {}, "message": {}, "retryable": {}, "data": {},
}

// Bot API token shape (digits:alphanum). No \b — Deny embedded bypass
// (e.g. x12345:abcdefghijklmnopqrst_y).
var botTokenShape = regexp.MustCompile(`(?i)\d{5,}:[A-Za-z0-9_-]{20,}`)

// Telegram API hash is Exact 32 hex chars (TELEGRAM_API_HASH). No \b —
// Deny embedded bypass between word characters.
var apiHashShape = regexp.MustCompile(`(?i)[a-f0-9]{32}`)

func containsSecret(s string) bool {
	return botTokenShape.MatchString(s) || apiHashShape.MatchString(s)
}

// safeQuote returns a %q-like rendering that never embeds secret-shaped text.
func safeQuote(s string) string {
	if containsSecret(s) {
		return `"[redacted]"`
	}
	return fmt.Sprintf("%q", s)
}

// New builds an Envelope or refuses illegal status / secret-bearing message/code.
func New(status Status, code, message string, retryable bool, data json.RawMessage) (Envelope, error) {
	switch status {
	case StatusSuccess, StatusFailed, StatusRefused:
	default:
		// Deny formatting untrusted status into errors (secret-shaped status).
		return Envelope{}, fmt.Errorf("%w: %s", ErrInvalidStatus, safeQuote(string(status)))
	}
	if containsSecret(message) || containsSecret(code) {
		return Envelope{}, ErrTokenInMessage
	}
	if data == nil {
		data = json.RawMessage("null")
	}
	return Envelope{
		Status:    status,
		Code:      code,
		Message:   message,
		Retryable: retryable,
		Data:      data,
	}, nil
}

// MustNew panics on illegal envelope — for tests/fixtures only.
func MustNew(status Status, code, message string, retryable bool, data json.RawMessage) Envelope {
	env, err := New(status, code, message, retryable, data)
	if err != nil {
		panic(err)
	}
	return env
}

// ExitCode maps status → process exit.
func (e Envelope) ExitCode() int {
	switch e.Status {
	case StatusSuccess:
		return ExitSuccess
	case StatusRefused:
		return ExitRefused
	default:
		return ExitFailed
	}
}

// WriteJSON encodes the envelope as one JSON object + newline.
// Re-applies New guards so callers cannot bypass secret/shape invariants.
func (e Envelope) WriteJSON(w interface{ Write([]byte) (int, error) }) error {
	if _, err := New(e.Status, e.Code, e.Message, e.Retryable, e.Data); err != nil {
		return err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err := w.Write(b); err != nil {
		return err
	}
	_, err = w.Write([]byte("\n"))
	return err
}

func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// decodeStringField refuses JSON null (encoding/json would silently zero a string).
func decodeStringField(raw json.RawMessage, field string) (string, error) {
	if isJSONNull(raw) {
		return "", fmt.Errorf("%w: %s", ErrInvalidFieldType, field)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalidFieldType, field)
	}
	return s, nil
}

// decodeBoolField refuses JSON null (encoding/json would silently zero a bool).
func decodeBoolField(raw json.RawMessage, field string) (bool, error) {
	if isJSONNull(raw) {
		return false, fmt.Errorf("%w: %s", ErrInvalidFieldType, field)
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, fmt.Errorf("%w: %s", ErrInvalidFieldType, field)
	}
	return b, nil
}

// assertNoDuplicateKeys refuses last-key-wins secret bypass on the root object.
func assertNoDuplicateKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return fmt.Errorf("%w: root", ErrInvalidFieldType)
	}
	seen := make(map[string]struct{}, 8)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("%w: key", ErrInvalidFieldType)
		}
		if _, dup := seen[key]; dup {
			return fmt.Errorf("%w: %s", ErrDuplicateField, safeQuote(key))
		}
		seen[key] = struct{}{}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	return nil
}

// ValidateRaw fails closed on unknown shape, duplicate keys, wrong field types,
// illegal status, and secrets in message/code (never leaks secrets into errors).
func ValidateRaw(raw []byte) error {
	if err := assertNoDuplicateKeys(raw); err != nil {
		return err
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return err
	}
	for k := range probe {
		if _, ok := envelopeKeys[k]; !ok {
			return fmt.Errorf("%w: %s", ErrUnknownField, safeQuote(k))
		}
	}
	required := []string{"status", "code", "message", "retryable", "data"}
	for _, k := range required {
		if _, ok := probe[k]; !ok {
			return fmt.Errorf("%w: %s", ErrMissingField, safeQuote(k))
		}
	}

	st, err := decodeStringField(probe["status"], "status")
	if err != nil {
		return err
	}
	switch Status(st) {
	case StatusSuccess, StatusFailed, StatusRefused:
	default:
		if containsSecret(st) {
			return ErrTokenInError
		}
		return fmt.Errorf("%w: %s", ErrInvalidStatus, safeQuote(st))
	}

	code, err := decodeStringField(probe["code"], "code")
	if err != nil {
		return err
	}
	if containsSecret(code) {
		return ErrTokenInMessage
	}

	msg, err := decodeStringField(probe["message"], "message")
	if err != nil {
		return err
	}
	if containsSecret(msg) {
		return ErrTokenInMessage
	}

	if _, err := decodeBoolField(probe["retryable"], "retryable"); err != nil {
		return err
	}

	// data must be present JSON (null/object/array/scalar) — reject empty raw.
	// JSON null is allowed for data only.
	if len(probe["data"]) == 0 {
		return fmt.Errorf("%w: data", ErrInvalidFieldType)
	}
	if !json.Valid(probe["data"]) {
		return fmt.Errorf("%w: data", ErrInvalidFieldType)
	}
	return nil
}

// StripSensitive returns message with secret-shaped substrings removed (defense in depth).
func StripSensitive(message string) string {
	out := botTokenShape.ReplaceAllString(message, "[redacted]")
	out = apiHashShape.ReplaceAllString(out, "[redacted]")
	return strings.TrimSpace(out)
}
