package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmitCreateResultFileOmitsToken(t *testing.T) {
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf}
	dest := filepath.Join(t.TempDir(), "tok.json")
	code, err := EmitCreateResult(s, "file:"+dest, true, CreateResult{
		OperationID: "op-1",
		Username:    "nbot",
		Token:       "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcd",
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	data, _ := env["data"].(map[string]any)
	if _, ok := data["token"]; ok {
		t.Fatalf("file: sink must omit token in data: %#v", data)
	}
	if data["operation_id"] != "op-1" {
		t.Fatalf("operation_id: %#v", data)
	}
}

func TestEmitCreateResultStdoutJSONForcesJSON(t *testing.T) {
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf}
	// asJSON=false — stdout-json Must still force JSON envelope.
	code, err := EmitCreateResult(s, "stdout-json", false, CreateResult{
		OperationID: "op-2",
		Username:    "nbot",
		Token:       "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcd",
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("exit %d out=%s", code, out.String())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("forced JSON required: %v / %q", err, out.String())
	}
	data, _ := env["data"].(map[string]any)
	if data["token"] == nil || data["operation_id"] != "op-2" {
		t.Fatalf("data: %#v", data)
	}
	if !strings.Contains(errBuf.String(), "WARN:") {
		t.Fatalf("expected stderr WARN, got %q", errBuf.String())
	}
	if strings.Contains(out.String(), "WARN:") {
		t.Fatal("WARN leaked onto stdout")
	}
}

// failWriter always fails the write (simulates /dev/full-class sink).
type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) {
	return 0, errDevFull
}

var errDevFull = errString("no space left on device")

type errString string

func (e errString) Error() string { return string(e) }

func TestEmitCreateResultStdoutJSONForcesJSONOnFailure(t *testing.T) {
	var out, errBuf bytes.Buffer
	// Out fails; asJSON=false — refuse Must still be Exact JSON (not human line).
	s := Streams{Out: failWriter{}, Err: &errBuf}
	_, err := EmitCreateResult(s, "stdout-json", false, CreateResult{
		OperationID: "op-3",
		Username:    "nbot",
		Token:       "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcd",
	})
	if err == nil {
		t.Fatal("expected deliver failure")
	}
	// failWriter rejects Deliver before any bytes; writeResult then targets same
	// Out — capture via a second call path using Buffer after proving code path
	// with a writer that fails only the first Write (Deliver) then accepts refuse.
	var out2, err2 bytes.Buffer
	s2 := Streams{Out: &flipWriter{failFirst: true, buf: &out2}, Err: &err2}
	_, err = EmitCreateResult(s2, "stdout-json", false, CreateResult{
		OperationID: "op-3",
		Username:    "nbot",
		Token:       "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcd",
	})
	if err == nil {
		t.Fatal("expected refuse after deliver failure")
	}
	line := out2.String()
	if strings.HasPrefix(line, "refused ") || strings.HasPrefix(line, "failed ") {
		t.Fatalf("human envelope when asJSON=false: %q", line)
	}
	var env map[string]any
	if jerr := json.Unmarshal(out2.Bytes(), &env); jerr != nil {
		t.Fatalf("forced JSON refuse required: %v / %q", jerr, line)
	}
	if env["status"] != "refused" {
		t.Fatalf("status=%v", env["status"])
	}
	_ = out // first path exercised failWriter
}

// flipWriter fails the first Write (Deliver payload) then accepts subsequent
// writes so the forced-JSON refuse envelope can be asserted (zero-byte path).
type flipWriter struct {
	failFirst bool
	failed    bool
	buf       *bytes.Buffer
}

func (w *flipWriter) Write(p []byte) (int, error) {
	if w.failFirst && !w.failed {
		w.failed = true
		return 0, errDevFull
	}
	return w.buf.Write(p)
}

// partialThenTrap returns a short write on the first call, then errors if a
// second Write is attempted (exactly-one envelope / no second refuse).
type partialThenTrap struct {
	buf    bytes.Buffer
	writes int
}

func (w *partialThenTrap) Write(p []byte) (int, error) {
	w.writes++
	if w.writes == 1 {
		n := len(p) / 2
		if n < 1 {
			n = 1
		}
		_, _ = w.buf.Write(p[:n])
		return n, nil
	}
	return 0, errString("second stdout write forbidden")
}

func TestEmitCreateResultStdoutJSONNoSecondEnvelopeAfterPartial(t *testing.T) {
	var errBuf bytes.Buffer
	w := &partialThenTrap{}
	s := Streams{Out: w, Err: &errBuf}
	_, err := EmitCreateResult(s, "stdout-json", false, CreateResult{
		OperationID: "op-4",
		Username:    "nbot",
		Token:       "12345:ABCDEFGHIJKLMNOPQRSTUVWXYZabcd",
	})
	if err == nil {
		t.Fatal("expected deliver failure after short write")
	}
	if w.writes != 1 {
		t.Fatalf("writes=%d want 1 (no second envelope)", w.writes)
	}
	if !strings.Contains(errBuf.String(), "no second envelope") {
		t.Fatalf("expected stderr note, got %q", errBuf.String())
	}
	if strings.Contains(errBuf.String(), "12345:") {
		t.Fatal("token leaked on stderr")
	}
}
