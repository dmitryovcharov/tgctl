package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// File is the v1 declarative mint catalog shape (JSON for this contract slice).
type File struct {
	Bots []Row `json:"bots"`
}

// Row is one mint row (optional per-row sink when not using --sink-template).
type Row struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Sink     string `json:"sink,omitempty"`
}

var allowedTopKeys = map[string]struct{}{"bots": {}}
var allowedRowKeys = map[string]struct{}{
	"name": {}, "username": {}, "sink": {},
}

// LoadJSON reads a JSON catalog from path (fail-closed on unknown keys).
func LoadJSON(path string) (File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return File{}, refuse(CodeInvalidArgs, "catalog file unreadable")
	}
	return LoadJSONBytes(raw)
}

// LoadJSONBytes parses catalog JSON bytes (fail-closed).
func LoadJSONBytes(raw []byte) (File, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return File{}, refuse(CodeInvalidArgs, "catalog JSON invalid")
	}
	for k := range probe {
		if _, ok := allowedTopKeys[k]; !ok {
			return File{}, refuse(CodeUnknownKey, fmt.Sprintf("unknown catalog key %q", k))
		}
	}
	botsRaw, ok := probe["bots"]
	if !ok {
		return File{}, refuse(CodeInvalidArgs, "catalog bots list is required")
	}
	var rowRaws []json.RawMessage
	if err := json.Unmarshal(botsRaw, &rowRaws); err != nil {
		return File{}, refuse(CodeInvalidArgs, "catalog bots must be an array")
	}
	if len(rowRaws) == 0 {
		return File{}, refuse(CodeInvalidArgs, "catalog bots list is empty")
	}
	bots := make([]Row, 0, len(rowRaws))
	for i, rr := range rowRaws {
		var rowProbe map[string]json.RawMessage
		if err := json.Unmarshal(rr, &rowProbe); err != nil {
			return File{}, refuse(CodeInvalidArgs, fmt.Sprintf("catalog row %d invalid", i))
		}
		for k := range rowProbe {
			if _, ok := allowedRowKeys[k]; !ok {
				return File{}, refuse(CodeUnknownKey, fmt.Sprintf("unknown catalog row key %q", k))
			}
		}
		var row Row
		if err := json.Unmarshal(rr, &row); err != nil {
			return File{}, refuse(CodeInvalidArgs, fmt.Sprintf("catalog row %d decode failed", i))
		}
		bots = append(bots, row)
	}
	return File{Bots: bots}, nil
}

// ValidateSinkXor enforces strict xor: either --sink-template for all rows
// or every row has its own sink (Deny mixing template + partial per-row).
func ValidateSinkXor(cf File, sinkTemplate string) error {
	tmpl := strings.TrimSpace(sinkTemplate)
	hasTmpl := tmpl != ""
	anyRow := false
	allHave := len(cf.Bots) > 0
	if len(cf.Bots) == 0 {
		return refuse(CodeInvalidArgs, "catalog bots list is empty")
	}
	for _, row := range cf.Bots {
		if strings.TrimSpace(row.Sink) != "" {
			anyRow = true
		} else {
			allHave = false
		}
	}
	if hasTmpl && anyRow {
		return refuse(CodeSinkXor, "strict xor: --sink-template cannot mix with per-row sink")
	}
	if !hasTmpl && !allHave {
		return refuse(CodeMissingSink, "each row needs sink, or pass --sink-template for all rows")
	}
	return nil
}
