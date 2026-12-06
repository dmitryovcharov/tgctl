
// Package bfparser classifies BotFather reply text (fail-closed, locale-gated).
package bfparser

// Class is the Exact closed classification set for v1.
type Class string

const (
	ClassAskName              Class = "ask_name"
	ClassAskUsername          Class = "ask_username"
	ClassSuccess              Class = "success"
	ClassUsernameOccupied     Class = "username_occupied"
	ClassNameInvalid          Class = "name_invalid"
	ClassTokenParseFailed     Class = "token_parse_failed"
	ClassBotIdentityMismatch  Class = "bot_identity_mismatch"
	ClassBotfatherUnexpected  Class = "botfather_unexpected"
)

// Locale is a documented BotFather UI locale code.
type Locale string

// Exact v1 supported locales — Deny silent fallback outside this set.
const (
	LocaleEN Locale = "en"
)

// SupportedLocales is the Exact documented locale list for v1.
var SupportedLocales = []Locale{LocaleEN}

// IsSupportedLocale reports whether locale is in the Exact v1 set.
func IsSupportedLocale(loc Locale) bool {
	for _, s := range SupportedLocales {
		if loc == s {
			return true
		}
	}
	return false
}
