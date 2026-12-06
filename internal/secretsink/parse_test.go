package secretsink_test

import (
	"testing"

	"tgctl/internal/secretsink"
)

func TestParseUnknownSink(t *testing.T) {
	_, _, err := secretsink.Parse("vault:x")
	if secretsink.CodeOf(err) != secretsink.CodeUnknownSink {
		t.Fatalf("got %v want %s", err, secretsink.CodeUnknownSink)
	}
}

func TestParseEmptyFilePath(t *testing.T) {
	_, _, err := secretsink.Parse("file:")
	if secretsink.CodeOf(err) != secretsink.CodeInvalidArgs {
		t.Fatalf("got %v want %s", err, secretsink.CodeInvalidArgs)
	}
}

func TestParseEmptySink(t *testing.T) {
	_, _, err := secretsink.Parse("   ")
	if secretsink.CodeOf(err) != secretsink.CodeInvalidArgs {
		t.Fatalf("got %v want %s", err, secretsink.CodeInvalidArgs)
	}
}

func TestParseOK(t *testing.T) {
	kind, path, err := secretsink.Parse("file:/tmp/tok.json")
	if err != nil || kind != secretsink.KindFile || path != "/tmp/tok.json" {
		t.Fatalf("file: got kind=%q path=%q err=%v", kind, path, err)
	}
	kind, path, err = secretsink.Parse("stdout-json")
	if err != nil || kind != secretsink.KindStdoutJSON || path != "" {
		t.Fatalf("stdout-json: got kind=%q path=%q err=%v", kind, path, err)
	}
}
