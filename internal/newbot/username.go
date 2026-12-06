package newbot

import (
	"strings"
	"unicode/utf8"

	"tgctl/internal/bfparser"
)

const (
	usernameMinLen = 5
	usernameMaxLen = 32
	usernameSuffix = "bot"
)

// NormalizeUsername is the single documented normalize fn for resume-key store+compare
// and BotFather identity checks: strip leading `@`, Unicode case-fold.
// SSOT shared with bfparser (Must 2).
func NormalizeUsername(u string) string {
	return bfparser.NormalizeUsername(u)
}

// ValidateUsername applies local charset/length/`bot` suffix checks only.
// Success Does Not mean the username is available — BotFather is authoritative.
// Refuse messages Must never claim free/available/unoccupied.
func ValidateUsername(raw string) error {
	u := strings.TrimSpace(raw)
	if u == "" {
		return refuse(CodeUsernameInvalid, "username required (local charset/length/suffix only; BotFather is authoritative)")
	}
	u = strings.TrimPrefix(u, "@")
	n := utf8.RuneCountInString(u)
	if n < usernameMinLen || n > usernameMaxLen {
		return refuse(CodeUsernameInvalid, "username length must be 5–32 (local check only; BotFather is authoritative)")
	}
	for i := 0; i < len(u); i++ {
		c := u[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
		if !ok {
			return refuse(CodeUsernameInvalid, "username charset must be [A-Za-z0-9_] (local check only; BotFather is authoritative)")
		}
	}
	if !strings.HasSuffix(strings.ToLower(u), usernameSuffix) {
		return refuse(CodeUsernameInvalid, "username must end with bot suffix (local check only; BotFather is authoritative)")
	}
	return nil
}

// ClaimsAvailability reports whether a message wrongly treats local validation
// as an availability proof (Deny).
func ClaimsAvailability(msg string) bool {
	m := strings.ToLower(msg)
	for _, bad := range []string{"available", "unoccupied", "free to use", "not taken", "is free"} {
		if strings.Contains(m, bad) {
			return true
		}
	}
	return false
}
