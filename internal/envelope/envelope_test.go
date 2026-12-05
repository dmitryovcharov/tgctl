package envelope

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestUnknownStatusRejected(t *testing.T) {
	_, err := New(Status("weird"), "x", "msg", false, nil)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("want ErrInvalidStatus, got %v", err)
	}
}

func TestTokenInMessageDenied(t *testing.T) {
	tok := "1234567890:AAExampleTokenValueHereZZZZZZ"
	_, err := New(StatusRefused, "x", "leaked "+tok, false, nil)
	if !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("want ErrTokenInMessage, got %v", err)
	}
}

func TestValidateRawUnknownStatus(t *testing.T) {
	raw := []byte(`{"status":"weird","code":"c","message":"m","retryable":false,"data":null}`)
	if err := ValidateRaw(raw); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("want ErrInvalidStatus, got %v", err)
	}
}

func TestValidateRawRejectsUnknownKeys(t *testing.T) {
	raw := []byte(`{"status":"success","code":"ok","message":"ok","retryable":false,"data":null,"extra":1}`)
	err := ValidateRaw(raw)
	if !errors.Is(err, ErrUnknownField) {
		t.Fatalf("want ErrUnknownField, got %v", err)
	}
}

func TestValidateRawRejectsWrongRetryableType(t *testing.T) {
	raw := []byte(`{"status":"success","code":"ok","message":"ok","retryable":"false","data":null}`)
	err := ValidateRaw(raw)
	if !errors.Is(err, ErrInvalidFieldType) {
		t.Fatalf("want ErrInvalidFieldType, got %v", err)
	}
}

func TestValidateRawTokenStatusDoesNotLeakIntoError(t *testing.T) {
	tok := "12345:ABCDEFGHIJKLMNOPQRST"
	raw := []byte(`{"status":"` + tok + `","code":"x","message":"ok","retryable":false,"data":null}`)
	err := ValidateRaw(raw)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), tok) {
		t.Fatalf("token leaked into error: %v", err)
	}
	if !errors.Is(err, ErrTokenInError) && !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("want token/status refuse, got %v", err)
	}
}

func TestNewTokenStatusDoesNotLeakIntoError(t *testing.T) {
	tok := "12345:ABCDEFGHIJKLMNOPQRST"
	_, err := New(Status(tok), "x", "ok", false, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), tok) {
		t.Fatalf("token leaked into error: %v", err)
	}
}

func TestValidateRawRejectsNullScalars(t *testing.T) {
	raw := []byte(`{"status":"success","code":null,"message":null,"retryable":null,"data":null}`)
	err := ValidateRaw(raw)
	if !errors.Is(err, ErrInvalidFieldType) {
		t.Fatalf("want ErrInvalidFieldType, got %v", err)
	}
}

func TestValidateRawAllowsNullDataOnly(t *testing.T) {
	raw := []byte(`{"status":"success","code":"ok","message":"ok","retryable":false,"data":null}`)
	if err := ValidateRaw(raw); err != nil {
		t.Fatalf("data null must be allowed, got %v", err)
	}
}

func TestValidateRawRejectsNullStatus(t *testing.T) {
	raw := []byte(`{"status":null,"code":"ok","message":"ok","retryable":false,"data":null}`)
	if err := ValidateRaw(raw); !errors.Is(err, ErrInvalidFieldType) {
		t.Fatalf("want ErrInvalidFieldType for null status, got %v", err)
	}
}

func TestAPIHashInMessageDenied(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef"
	_, err := New(StatusFailed, "error", "Telegram API hash: "+hash, false, nil)
	if !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("want ErrTokenInMessage for API hash, got %v", err)
	}
	raw := []byte(`{"status":"failed","code":"error","message":"Telegram API hash: ` + hash + `","retryable":false,"data":null}`)
	if err := ValidateRaw(raw); !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("ValidateRaw want ErrTokenInMessage, got %v", err)
	}
}

func TestValidateRawRejectsDuplicateKeys(t *testing.T) {
	// First message carries a bot token; last-key-wins would hide it.
	raw := []byte(`{"status":"success","code":"ok","message":"12345:ABCDEFGHIJKLMNOPQRSTUVWXYZ","message":"safe","retryable":false,"data":null}`)
	err := ValidateRaw(raw)
	if !errors.Is(err, ErrDuplicateField) {
		t.Fatalf("want ErrDuplicateField, got %v", err)
	}
}

func TestWriteJSONEnforcesSecretGuard(t *testing.T) {
	tok := "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcdef"
	env := Envelope{
		Status:    StatusSuccess,
		Code:      "ok",
		Message:   tok,
		Retryable: false,
		Data:      json.RawMessage("null"),
	}
	var buf strings.Builder
	if err := env.WriteJSON(&buf); !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("want ErrTokenInMessage from WriteJSON, got %v; out=%q", err, buf.String())
	}
	if buf.Len() != 0 {
		t.Fatalf("WriteJSON must not emit on refuse, got %q", buf.String())
	}
}

func TestEmbeddedBotTokenDenied(t *testing.T) {
	msg := "x12345:abcdefghijklmnopqrst_y"
	_, err := New(StatusFailed, "x", msg, false, nil)
	if !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("want ErrTokenInMessage for embedded bot token, got %v", err)
	}
	raw := []byte(`{"status":"failed","code":"x","message":"` + msg + `","retryable":false,"data":null}`)
	if err := ValidateRaw(raw); !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("ValidateRaw want ErrTokenInMessage, got %v", err)
	}
}

func TestEmbeddedAPIHashDenied(t *testing.T) {
	msg := "x0123456789abcdef0123456789abcdefy"
	_, err := New(StatusFailed, "failed", msg, false, nil)
	if !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("want ErrTokenInMessage for embedded API hash, got %v", err)
	}
	raw := []byte(`{"status":"failed","code":"failed","message":"` + msg + `","retryable":false,"data":null}`)
	if err := ValidateRaw(raw); !errors.Is(err, ErrTokenInMessage) {
		t.Fatalf("ValidateRaw want ErrTokenInMessage, got %v", err)
	}
}
