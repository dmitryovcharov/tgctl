package secretsink_test

import "testing"

const (
	testOp    = "op-1"
	testUser  = "mybot"
	testToken = "12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz"
)

func safeTempDir(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}
