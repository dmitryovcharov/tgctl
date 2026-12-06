package secretsink

import (
	"errors"
	"fmt"
	"regexp"
)

// Error is a fail-closed sink refuse / write failure. Msg Must never contain
// a raw bot token (Must 3).
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Msg)
}

// CodeOf returns Exact refuse code from Error, or "".
func CodeOf(err error) string {
	var se *Error
	if errors.As(err, &se) {
		return se.Code
	}
	return ""
}

// Bot API token shape — same family as envelope (Deny embedding in Msg).
var botTokenShape = regexp.MustCompile(`(?i)\d{5,}:[A-Za-z0-9_-]{20,}`)

func containsToken(s string) bool {
	return botTokenShape.MatchString(s)
}

func refuse(code, msg string) error {
	if containsToken(msg) {
		return &Error{Code: CodeTokenInMessage, Msg: "token denied in error surface"}
	}
	return &Error{Code: code, Msg: msg}
}
