package usersession_test

import (
	"errors"
	"testing"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tgerr"

	"tgctl/internal/usersession"
)

func TestMapAuth_PhoneCodeInvalid(t *testing.T) {
	m := usersession.MapAuthError(tgerr.New(400, "PHONE_CODE_INVALID"))
	if m.Code != usersession.CodePhoneInvalid || m.Status != "failed" {
		t.Fatalf("%+v", m)
	}
}

func TestMapAuth_PasswordInvalid(t *testing.T) {
	m := usersession.MapAuthError(auth.ErrPasswordInvalid)
	if m.Code != usersession.CodePasswordInvalid {
		t.Fatalf("%+v", m)
	}
}

func TestMapAuth_OtherFailed(t *testing.T) {
	m := usersession.MapAuthError(errors.New("boom"))
	if m.Code != usersession.CodeAuthFailed || m.Status != "failed" {
		t.Fatalf("%+v", m)
	}
}
