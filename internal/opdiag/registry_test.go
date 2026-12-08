package opdiag_test

import (
	"testing"

	"tgctl/internal/dialogue"
	"tgctl/internal/opdiag"
	"tgctl/internal/secretsink"
	"tgctl/internal/usersession"
)

func TestTaxonomyMinimumClasses(t *testing.T) {
	need := []string{
		usersession.RefuseBusy,
		usersession.RefuseACL,
		secretsink.CodeACLDenied,
		usersession.RefuseUnsafePath,
		usersession.RefuseReparse,
		usersession.RefuseUnsupportedFS,
		secretsink.CodePlatformUnsupported,
		dialogue.CodeDialogueUnknown,
		dialogue.CodeSchemaUnsupported,
	}
	for _, code := range need {
		c, ok := opdiag.Lookup(code)
		if !ok {
			t.Fatalf("missing taxonomy class %q", code)
		}
		if c.OperatorAction == "" {
			t.Fatalf("%s: empty OperatorAction", code)
		}
	}
}

func TestRetryableSemantics(t *testing.T) {
	if !opdiag.ResolveRetryable(usersession.RefuseBusy, false) {
		t.Fatal("session_busy should be retryable (same op after lock frees)")
	}
	if opdiag.ResolveRetryable(dialogue.CodeDialogueUnknown, true) {
		t.Fatal("dialogue_unknown must not be retryable even if caller hints true")
	}
	if opdiag.ResolveRetryable("totally_unknown_code", true) {
		t.Fatal("unregistered code must not advertise retryable")
	}
}

func TestBuildContextNoSecrets(t *testing.T) {
	ctx, ok := opdiag.BuildContext(usersession.RefuseBusy, "session.lock")
	if !ok {
		t.Fatal("expected context")
	}
	if ctx.Resource != opdiag.ResourceSession {
		t.Fatalf("resource=%q", ctx.Resource)
	}
	raw, err := opdiag.MarshalContextJSON(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if containsBotTokenShape(s) {
		t.Fatalf("context leaked token shape: %s", s)
	}
}

func containsBotTokenShape(s string) bool {
	// Mirror envelope bot-token heuristic loosely for test.
	for i := 0; i+26 < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j-i >= 5 && j < len(s) && s[j] == ':' {
				return true
			}
		}
	}
	return false
}
