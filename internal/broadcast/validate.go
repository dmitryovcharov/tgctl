package broadcast

import (
	"fmt"
	"regexp"
	"strings"
)

// Bot API token shape (digits:alphanum) — same family as envelope secret detect.
var tokenShape = regexp.MustCompile(`^\d{5,}:[A-Za-z0-9_-]{20,}$`)

// Dest: numeric chat id (optional leading -) or @username.
// Telegram usernames are Exact 5–32 chars excluding @ (letters/digits/_).
// Deny silent accept of short handles like @abcd (4).
var destShape = regexp.MustCompile(`^(?:-?\d{1,20}|@[A-Za-z][A-Za-z0-9_]{4,31})$`)

type codedError struct {
	code string
	msg  string
}

func (e *codedError) Error() string { return e.msg }

func refuse(code, msg string) error {
	return &codedError{code: code, msg: msg}
}

// CodeOf returns Exact refuse code for broadcast errors.
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	if ce, ok := err.(*codedError); ok {
		return ce.code
	}
	return ""
}

// ValidateToken refuses missing/invalid bot tokens (Must 2).
func ValidateToken(token string) error {
	t := strings.TrimSpace(token)
	if t == "" {
		return refuse(CodeMissingToken, "bot token required")
	}
	if !tokenShape.MatchString(t) {
		return refuse(CodeTokenInvalid, "bot token shape invalid")
	}
	return nil
}

// ValidateDest refuses one empty/invalid destination.
func ValidateDest(dest string) error {
	d := strings.TrimSpace(dest)
	if d == "" {
		return refuse(CodeMissingDest, "broadcast destination required")
	}
	if !destShape.MatchString(d) {
		return refuse(CodeDestInvalid, "broadcast destination invalid")
	}
	return nil
}

// ValidateDests validates every dest before any send (Deny partial fan-out).
func ValidateDests(dests []string) error {
	if len(dests) == 0 {
		return refuse(CodeMissingDest, "at least one --dest required")
	}
	for i, d := range dests {
		if err := ValidateDest(d); err != nil {
			return refuse(CodeOf(err), fmt.Sprintf("dest[%d]: %s", i, err.Error()))
		}
	}
	return nil
}

// ValidateText refuses missing/empty message text.
func ValidateText(text string) error {
	if strings.TrimSpace(text) == "" {
		return refuse(CodeMissingText, "broadcast --text required")
	}
	return nil
}
