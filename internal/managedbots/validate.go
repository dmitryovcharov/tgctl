package managedbots

import (
	"strings"

	"tgctl/internal/newbot"
)

type codedError struct {
	code string
	msg  string
}

func (e *codedError) Error() string { return e.msg }

func refuse(code, msg string) error {
	return &codedError{code: code, msg: msg}
}

// CodeOf returns Exact refuse code for managedbots errors.
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	if ce, ok := err.(*codedError); ok {
		return ce.code
	}
	// Map newbot username invalid into managed codes.
	if c := newbot.CodeOf(err); c == newbot.CodeUsernameInvalid {
		return CodeUsernameInvalid
	}
	if c := newbot.CodeOf(err); c != "" {
		return c
	}
	return ""
}

// ValidateName refuses missing/blank display name.
func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return refuse(CodeMissingName, "managed create --name required")
	}
	return nil
}

// ValidateUsername refuses missing/invalid bot username (Closed newbot rules).
func ValidateUsername(username string) error {
	if strings.TrimSpace(username) == "" {
		return refuse(CodeMissingUsername, "managed create --username required")
	}
	if err := newbot.ValidateUsername(username); err != nil {
		return refuse(CodeUsernameInvalid, err.Error())
	}
	return nil
}
