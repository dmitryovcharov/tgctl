package secretsink_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tgctl/internal/secretsink"
)

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return len(p) / 2, nil
}

type fullNThenErr struct{}

func (fullNThenErr) Write(p []byte) (int, error) {
	return len(p), errors.New("simulated post-write err")
}

func TestStdoutShortWriteRefused(t *testing.T) {
	s := &secretsink.StdoutJSONSink{Out: shortWriter{}, Err: &bytes.Buffer{}}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeWriteFailed {
		t.Fatalf("got %v want %s", err, secretsink.CodeWriteFailed)
	}
}

func TestStdoutFullNWithErrRefused(t *testing.T) {
	s := &secretsink.StdoutJSONSink{Out: fullNThenErr{}, Err: &bytes.Buffer{}}
	err := s.Deliver(testOp, testUser, testToken)
	if secretsink.CodeOf(err) != secretsink.CodeWriteFailed {
		t.Fatalf("got %v want %s", err, secretsink.CodeWriteFailed)
	}
}

func TestStdoutSuccessWarns(t *testing.T) {
	var out, errB bytes.Buffer
	s := &secretsink.StdoutJSONSink{Out: &out, Err: &errB}
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errB.String(), "WARN:") {
		t.Fatalf("expected WARN on stderr, got %q", errB.String())
	}
	if strings.Contains(errB.String(), testToken) {
		t.Fatal("token leaked on stderr WARN")
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout not JSON envelope: %v / %q", err, out.String())
	}
	var data map[string]string
	if err := json.Unmarshal(env["data"], &data); err != nil {
		t.Fatal(err)
	}
	if data["token"] != testToken || data["operation_id"] != testOp {
		t.Fatalf("data=%v", data)
	}
	// republish allowed (at-least-once)
	if err := s.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
}

func TestCollectorNoStdout(t *testing.T) {
	c := &secretsink.Collector{}
	if err := c.Deliver(testOp, testUser, testToken); err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != 1 || c.Items[0].Token != testToken {
		t.Fatalf("items=%+v", c.Items)
	}
}
