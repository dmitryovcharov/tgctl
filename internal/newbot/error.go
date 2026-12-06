package newbot

import "errors"

type codedError struct {
	code, msg string
}

func (e codedError) Error() string { return e.code + ": " + e.msg }
func (e codedError) Code() string  { return e.code }

func refuse(code, msg string) error { return codedError{code: code, msg: msg} }

// CodeOf extracts a refuse code when present.
func CodeOf(err error) string {
	var c codedError
	if errors.As(err, &c) {
		return c.code
	}
	return ""
}
