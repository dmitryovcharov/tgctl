package bfparser_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tgctl/internal/bfparser"
	"tgctl/internal/envelope"
)

func corpus(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "botfather", "en", name))
	if err != nil {
		t.Fatalf("read corpus %s: %v", name, err)
	}
	return string(b)
}

func TestUnsupportedLocale(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale: "ru",
		Text:   corpus(t, "ask_name.txt"),
	})
	if r.Class != bfparser.ClassBotfatherUnexpected {
		t.Fatalf("class=%s want botfather_unexpected", r.Class)
	}
	if r.Token != "" {
		t.Fatal("token must be empty on unexpected")
	}
}

func TestEmptyUnexpected(t *testing.T) {
	for _, text := range []string{"", "   ", "\n\t"} {
		r := bfparser.Parse(bfparser.Input{Locale: bfparser.LocaleEN, Text: text})
		if r.Class != bfparser.ClassBotfatherUnexpected {
			t.Fatalf("text=%q class=%s", text, r.Class)
		}
	}
}

func TestUnknownProseUnexpected(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale: bfparser.LocaleEN,
		Text:   corpus(t, "unexpected.txt"),
	})
	if r.Class != bfparser.ClassBotfatherUnexpected {
		t.Fatalf("class=%s", r.Class)
	}
}

func TestAskName(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale: bfparser.LocaleEN,
		Text:   corpus(t, "ask_name.txt"),
	})
	if r.Class != bfparser.ClassAskName {
		t.Fatalf("class=%s", r.Class)
	}
}

func TestAskUsername(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale: bfparser.LocaleEN,
		Text:   corpus(t, "ask_username.txt"),
	})
	if r.Class != bfparser.ClassAskUsername {
		t.Fatalf("class=%s", r.Class)
	}
}

func TestUsernameOccupied(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale: bfparser.LocaleEN,
		Text:   corpus(t, "username_occupied.txt"),
	})
	if r.Class != bfparser.ClassUsernameOccupied {
		t.Fatalf("class=%s", r.Class)
	}
}

func TestNameInvalid(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale: bfparser.LocaleEN,
		Text:   corpus(t, "name_invalid.txt"),
	})
	if r.Class != bfparser.ClassNameInvalid {
		t.Fatalf("class=%s", r.Class)
	}
}

func TestSuccessExtract(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale:            bfparser.LocaleEN,
		Text:              corpus(t, "success.txt"),
		RequestedUsername: "ExampleMintBot",
	})
	if r.Class != bfparser.ClassSuccess {
		t.Fatalf("class=%s", r.Class)
	}
	want := "1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw"
	if r.Token != want {
		t.Fatalf("token=%q want %q", r.Token, want)
	}
	if r.ObservedUsername != "ExampleMintBot" {
		t.Fatalf("observed=%q", r.ObservedUsername)
	}
}

func TestZeroTokenParseFailed(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale:            bfparser.LocaleEN,
		Text:              corpus(t, "success_zero_token.txt"),
		RequestedUsername: "ExampleMintBot",
	})
	if r.Class != bfparser.ClassTokenParseFailed {
		t.Fatalf("class=%s want token_parse_failed", r.Class)
	}
	if r.Token != "" {
		t.Fatal("token must be empty")
	}
}

func TestMultiTokenParseFailed(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale:            bfparser.LocaleEN,
		Text:              corpus(t, "success_multi_token.txt"),
		RequestedUsername: "ExampleMintBot",
	})
	if r.Class != bfparser.ClassTokenParseFailed {
		t.Fatalf("class=%s want token_parse_failed", r.Class)
	}
	if r.Token != "" {
		t.Fatal("token must be empty on multi-candidate")
	}
}

func TestIdentityMismatch(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale:            bfparser.LocaleEN,
		Text:              corpus(t, "success.txt"),
		RequestedUsername: "OtherBot",
	})
	if r.Class != bfparser.ClassBotIdentityMismatch {
		t.Fatalf("class=%s want bot_identity_mismatch", r.Class)
	}
	if r.Token != "" {
		t.Fatal("token Must not be returned on identity mismatch")
	}
	if r.ObservedUsername != "ExampleMintBot" {
		t.Fatalf("observed=%q", r.ObservedUsername)
	}
}

func TestNoScavengeFromNonSuccess(t *testing.T) {
	r := bfparser.Parse(bfparser.Input{
		Locale:            bfparser.LocaleEN,
		Text:              corpus(t, "scavenge_noise.txt"),
		RequestedUsername: "ExampleMintBot",
	})
	if r.Class != bfparser.ClassUsernameOccupied {
		t.Fatalf("class=%s — occupied phrase wins; Deny scavenger→success/token_parse", r.Class)
	}
	if r.Token != "" {
		t.Fatal("Deny scavenging token from non-success")
	}

	// Pure noise with a token-shaped line, no Exact class phrase.
	noise := "random tip\n1234567890:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw\n"
	r2 := bfparser.Parse(bfparser.Input{Locale: bfparser.LocaleEN, Text: noise})
	if r2.Class != bfparser.ClassBotfatherUnexpected {
		t.Fatalf("scavenge-only class=%s want botfather_unexpected", r2.Class)
	}
	if r2.Token != "" {
		t.Fatal("Deny scavenger fallback token")
	}
}

func TestRawBodyAndTokenDenied(t *testing.T) {
	text := corpus(t, "success.txt")
	r := bfparser.Parse(bfparser.Input{
		Locale:            bfparser.LocaleEN,
		Text:              text,
		RequestedUsername: "ExampleMintBot",
	})
	if r.Class != bfparser.ClassSuccess {
		t.Fatalf("class=%s", r.Class)
	}
	sum := r.SafeSummary()
	if strings.Contains(sum, r.Token) {
		t.Fatal("SafeSummary must not embed token")
	}
	if strings.Contains(sum, "Congratulations") || strings.Contains(sum, text) {
		t.Fatal("SafeSummary must not embed raw BotFather body")
	}
	// Ordinary envelope message path Must refuse token-shaped content.
	_, err := envelope.New(envelope.StatusRefused, "token_in_message", text, false, nil)
	if err != envelope.ErrTokenInMessage {
		t.Fatalf("envelope with raw success body: err=%v want ErrTokenInMessage", err)
	}
	_, err = envelope.New(envelope.StatusSuccess, "ok", "token="+r.Token, false, nil)
	if err != envelope.ErrTokenInMessage {
		t.Fatalf("envelope with token: err=%v want ErrTokenInMessage", err)
	}
}

func TestSupportedLocalesExact(t *testing.T) {
	if !bfparser.IsSupportedLocale(bfparser.LocaleEN) {
		t.Fatal("en must be supported")
	}
	if len(bfparser.SupportedLocales) != 1 || bfparser.SupportedLocales[0] != bfparser.LocaleEN {
		t.Fatalf("SupportedLocales=%v want Exact [en]", bfparser.SupportedLocales)
	}
}
