package secretsink

import "testing"

func TestTokenDeniedInError(t *testing.T) {
	token := "12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz"
	err := refuse(CodePathUnsafe, "failed for "+token)
	if CodeOf(err) != CodeTokenInMessage {
		t.Fatalf("got %v want %s", err, CodeTokenInMessage)
	}
}
