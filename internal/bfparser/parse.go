package bfparser

import (
	"regexp"
	"strings"
	"unicode"
)

// Input is one BotFather reply classify+extract attempt.
type Input struct {
	Locale            Locale
	Text              string
	RequestedUsername string
}

// Result is a fail-closed classification. Token is set Only on ClassSuccess.
// Callers Must not log Token or the raw Input.Text — use SafeSummary.
type Result struct {
	Class             Class
	Token             string
	ObservedUsername  string
}

// SafeSummary is the only ordinary log/error surface from this package.
// It never embeds raw BotFather bodies or extracted tokens.
func (r Result) SafeSummary() string {
	return "bfparser class=" + string(r.Class)
}

// Bot API token shape — aligned with envelope botTokenShape.
var tokenShape = regexp.MustCompile(`(?i)\d{5,}:[A-Za-z0-9_-]{20,}`)

var tMeUser = regexp.MustCompile(`(?i)t\.me/([A-Za-z0-9_]+)`)

// Parse classifies BotFather text for a documented locale.
// Unknown locale / unmatched text → ClassBotfatherUnexpected.
// Success extract is gated on positive success identification; scavenger
// fallback from non-success text is Denied.
func Parse(in Input) Result {
	if !IsSupportedLocale(in.Locale) {
		return Result{Class: ClassBotfatherUnexpected}
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return Result{Class: ClassBotfatherUnexpected}
	}

	switch in.Locale {
	case LocaleEN:
		return parseEN(text, in.RequestedUsername)
	default:
		// Unreachable while SupportedLocales == {en}; fail-closed.
		return Result{Class: ClassBotfatherUnexpected}
	}
}

func parseEN(text, requested string) Result {
	switch {
	case strings.Contains(text, enAskName):
		return Result{Class: ClassAskName}
	case strings.Contains(text, enAskUsername):
		return Result{Class: ClassAskUsername}
	case strings.Contains(text, enOccupied):
		return Result{Class: ClassUsernameOccupied}
	case strings.Contains(text, enNameInvalid):
		return Result{Class: ClassNameInvalid}
	case strings.Contains(text, enSuccessDone) && strings.Contains(text, enSuccessToken):
		return extractSuccess(text, requested)
	default:
		// Token-shaped noise in non-success text Must not become token_parse_failed.
		return Result{Class: ClassBotfatherUnexpected}
	}
}

func extractSuccess(text, requested string) Result {
	window := tokenWindow(text)
	matches := tokenShape.FindAllString(window, -1)
	if len(matches) != 1 {
		return Result{Class: ClassTokenParseFailed}
	}
	observed := observedUsername(text)
	if NormalizeUsername(observed) != NormalizeUsername(requested) {
		return Result{
			Class:            ClassBotIdentityMismatch,
			ObservedUsername: observed,
		}
	}
	return Result{
		Class:            ClassSuccess,
		Token:            matches[0],
		ObservedUsername: observed,
	}
}

// tokenWindow returns the Exact success token section (Deny whole-message scan).
func tokenWindow(text string) string {
	idx := strings.Index(text, enSuccessToken)
	if idx < 0 {
		return ""
	}
	rest := text[idx+len(enSuccessToken):]
	if end := strings.Index(rest, enTokenKeepSafe); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

func observedUsername(text string) string {
	m := tMeUser.FindStringSubmatch(text)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

// NormalizeUsername strips a leading @ and Unicode-casefolds.
// Empty stays empty (mismatch vs any non-empty requested).
// SSOT for bot-create resume key + success identity compare (Must: one normalize fn).
func NormalizeUsername(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimPrefix(u, "@")
	var b strings.Builder
	b.Grow(len(u))
	for _, r := range u {
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
