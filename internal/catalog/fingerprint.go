package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// fingerprintPayload is the deterministic canonical serialization for Must 2.
// Excludes timestamps and absolute path to the catalog file.
type fingerprintPayload struct {
	SchemaVersion int                     `json:"schema_version"`
	Rows          []fingerprintRowPayload `json:"rows"`
}

type fingerprintRowPayload struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Sink     string `json:"sink"`
}

// Fingerprint returns SHA-256 hex of deterministic canonical serialization.
// Row order is part of the fingerprint (Must 1/2).
func Fingerprint(prep Prepared) string {
	payload := fingerprintPayload{
		SchemaVersion: prep.SchemaVersion,
		Rows:          make([]fingerprintRowPayload, len(prep.Rows)),
	}
	for i, r := range prep.Rows {
		payload.Rows[i] = fingerprintRowPayload{
			Name:     r.Name,
			Username: r.NormUsername,
			Sink:     r.Sink.Spec,
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		// Deterministic structs must always marshal; treat as invariant.
		return fmt.Sprintf("marshal_failed:%v", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
