package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// CatalogFile is the v1 declarative mint catalog shape (JSON for this contract slice).
type CatalogFile struct {
	Bots []CatalogRow `json:"bots"`
}

// CatalogRow is one mint row.
type CatalogRow struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Sink     string `json:"sink,omitempty"`
}

// LoadCatalog reads a JSON catalog from path (fail-closed on unknown keys).
func LoadCatalog(path string) (CatalogFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return CatalogFile{}, err
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return CatalogFile{}, err
	}
	for k := range probe {
		if k != "bots" {
			return CatalogFile{}, fmt.Errorf("unknown catalog key %q", k)
		}
	}
	var cf CatalogFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		return CatalogFile{}, err
	}
	return cf, nil
}

// ValidateSinkXor enforces strict xor: either --sink-template for all rows
// or every row has its own sink (Deny mixing template + partial per-row).
// Returns Exact refuse code or "".
func ValidateSinkXor(cf CatalogFile, sinkTemplate string) string {
	tmpl := strings.TrimSpace(sinkTemplate)
	hasTmpl := tmpl != ""
	anyRow := false
	allHave := len(cf.Bots) > 0
	if len(cf.Bots) == 0 {
		return "invalid_args"
	}
	for _, row := range cf.Bots {
		if strings.TrimSpace(row.Sink) != "" {
			anyRow = true
		} else {
			allHave = false
		}
	}
	if hasTmpl && anyRow {
		return "sink_xor_violation"
	}
	if !hasTmpl && !allHave {
		return "missing_sink"
	}
	return ""
}
