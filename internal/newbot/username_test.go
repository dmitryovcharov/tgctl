package newbot_test

import (
	"strings"
	"testing"

	"tgctl/internal/newbot"
)

func TestValidateUsernameEmpty(t *testing.T) {
	err := newbot.ValidateUsername("  ")
	if newbot.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
	if newbot.ClaimsAvailability(err.Error()) {
		t.Fatal("Deny availability claim in refuse message")
	}
}

func TestValidateUsernameTooShort(t *testing.T) {
	err := newbot.ValidateUsername("nbot") // 4 chars
	if newbot.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestValidateUsernameTooLong(t *testing.T) {
	u := strings.Repeat("a", 30) + "bot" // 33
	err := newbot.ValidateUsername(u)
	if newbot.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestValidateUsernameBadCharset(t *testing.T) {
	err := newbot.ValidateUsername("bad-namebot")
	if newbot.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestValidateUsernameMissingSuffix(t *testing.T) {
	err := newbot.ValidateUsername("alpha")
	if newbot.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}

func TestValidateUsernameValid(t *testing.T) {
	if err := newbot.ValidateUsername("Demo_bot"); err != nil {
		t.Fatal(err)
	}
	if err := newbot.ValidateUsername("@Demo_Bot"); err != nil {
		t.Fatal(err)
	}
}

func TestNoAvailabilityClaimInMessages(t *testing.T) {
	msgs := []string{
		newbot.ValidateUsername("").Error(),
		newbot.ValidateUsername("ab").Error(),
		newbot.ValidateUsername("****bot").Error(),
		newbot.ValidateUsername("helloworld").Error(),
	}
	for _, m := range msgs {
		if newbot.ClaimsAvailability(m) {
			t.Fatalf("availability claim: %q", m)
		}
		if !strings.Contains(strings.ToLower(m), "authoritative") {
			t.Fatalf("Must cite BotFather authoritative: %q", m)
		}
	}
}
