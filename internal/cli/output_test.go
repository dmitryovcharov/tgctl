package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestEmitCreateResultFileOmitsToken(t *testing.T) {
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf}
	code, err := EmitCreateResult(s, "file:/tmp/tok.json", true, CreateResult{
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
