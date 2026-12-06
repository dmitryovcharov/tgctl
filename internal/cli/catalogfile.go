package cli

import "tgctl/internal/catalog"

// LoadCatalog reads a JSON catalog from path (fail-closed on unknown keys).
// Thin CLI wrapper around catalog.LoadJSON for Closed callers/tests.
func LoadCatalog(path string) (catalog.File, error) {
	return catalog.LoadJSON(path)
}

// ValidateSinkXor enforces strict xor and returns Exact refuse code or "".
func ValidateSinkXor(cf catalog.File, sinkTemplate string) string {
	err := catalog.ValidateSinkXor(cf, sinkTemplate)
	if err == nil {
		return ""
	}
	return catalog.CodeOf(err)
}
