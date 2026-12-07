package secretsink_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tgctl/internal/secretsink"
)

func TestParseResultRejectsUnknownFields(t *testing.T) {
	raw := []byte(`{"schema_version":1,"operation_id":"op-1","username":"bot","token":"12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz","unexpected":"x"}`)
	_, err := secretsink.ParseResult(raw)
	if secretsink.CodeOf(err) != secretsink.CodeSchemaInvalid {
		t.Fatalf("got %v want %s", err, secretsink.CodeSchemaInvalid)
	}
}

func TestParseResultRejectsUnsupportedSchema(t *testing.T) {
	raw := []byte(`{"schema_version":2,"operation_id":"op-1","username":"bot","token":"12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz"}`)
	_, err := secretsink.ParseResult(raw)
	if secretsink.CodeOf(err) != secretsink.CodeSchemaInvalid {
		t.Fatalf("got %v want %s", err, secretsink.CodeSchemaInvalid)
	}
}

func TestParseResultRejectsMissingField(t *testing.T) {
	raw := []byte(`{"schema_version":1,"operation_id":"op-1","username":"bot"}`)
	_, err := secretsink.ParseResult(raw)
	if secretsink.CodeOf(err) != secretsink.CodeSchemaInvalid {
		t.Fatalf("got %v want %s", err, secretsink.CodeSchemaInvalid)
	}
}

func TestUnknownFieldsNotIdempotentMatch(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("file sink only on darwin/linux")
	}
	dir := safeTempDir(t)
	dest := filepath.Join(dir, "token.json")
	s := &secretsink.FileSink{Path: dest}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	bad := []byte(`{"schema_version":1,"operation_id":"op-1","username":"mybot","token":"12345:ABCDEFGHIJKLMNOPQRSTUV_wxyz","extra":"1"}`)
	if err := os.WriteFile(dest, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeSchemaInvalid {
		t.Fatalf("got %v want %s", err, secretsink.CodeSchemaInvalid)
	}
}
