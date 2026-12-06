package catalog

import (
	"errors"
	"fmt"

	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
)

type codedError struct {
	code, msg string
}

func (e codedError) Error() string { return e.code + ": " + e.msg }
func (e codedError) Code() string  { return e.code }

func refuse(code, msg string) error { return codedError{code: code, msg: msg} }

// CodeOf extracts a refuse code from catalog / newbot / secretsink errors.
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	var c codedError
	if errors.As(err, &c) {
		return c.code
	}
	if code := newbot.CodeOf(err); code != "" {
		return code
	}
	if code := secretsink.CodeOf(err); code != "" {
		return code
	}
	return ""
}

// WrapFmt is a helper for tests / messages without secrets.
func WrapFmt(code, format string, args ...any) error {
	return refuse(code, fmt.Sprintf(format, args...))
}
