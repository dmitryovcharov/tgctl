package usersession

import (
	"errors"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tgerr"
)

// Mapped is an Exact product status for an auth error.
type Mapped struct {
	Status string // "refused" | "failed"
	Code   string
	Msg    string
}

// MapAuthError maps gotd/tg auth failures to Exact envelope codes.
// Deny silent retry — caller Must surface the code and stop.
func MapAuthError(err error) Mapped {
	if err == nil {
		return Mapped{Status: "success", Code: CodeLoginOK, Msg: "ok"}
	}
	if errors.Is(err, auth.ErrPasswordInvalid) || tgerr.Is(err, "PASSWORD_HASH_INVALID") {
		return Mapped{Status: "failed", Code: CodePasswordInvalid, Msg: "invalid 2FA password"}
	}
	if tgerr.Is(err, "PHONE_CODE_INVALID") || tgerr.Is(err, "PHONE_CODE_EXPIRED") {
		return Mapped{Status: "failed", Code: CodePhoneInvalid, Msg: "invalid or expired login code"}
	}
	if errors.Is(err, auth.ErrPasswordAuthNeeded) || tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
		// Flow should prompt; if it surfaces here, treat as failed incomplete.
		return Mapped{Status: "failed", Code: CodeAuthFailed, Msg: "2FA required but not completed"}
	}
	return Mapped{Status: "failed", Code: CodeAuthFailed, Msg: "authentication failed"}
}
