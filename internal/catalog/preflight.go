package catalog

import (
	"strings"

	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
)

// PreparedRow is one preflight-validated catalog row with normalized sink plan.
type PreparedRow struct {
	Index        int
	Name         string
	Username     string
	NormUsername string
	Sink         SinkPlan
}

// Prepared is the complete execution plan after full local preflight.
type Prepared struct {
	Rows          []PreparedRow
	Fingerprint   string
	SchemaVersion int
}

// Preflight validates the whole catalog before any BotFather send:
// sink xor · template expand · path preflight · usernames · names · dups · fingerprint.
func Preflight(cf File, sinkTemplate string) (Prepared, error) {
	if err := ValidateSinkXor(cf, sinkTemplate); err != nil {
		return Prepared{}, err
	}
	seenUser := map[string]int{}
	seenFile := map[string]int{}
	rows := make([]PreparedRow, 0, len(cf.Bots))
	for i, row := range cf.Bots {
		name := strings.TrimSpace(row.Name)
		if name == "" {
			return Prepared{}, refuse(CodeNameInvalid, "name required")
		}
		if err := newbot.ValidateUsername(row.Username); err != nil {
			return Prepared{}, err
		}
		norm := newbot.NormalizeUsername(row.Username)
		if prev, ok := seenUser[norm]; ok {
			return Prepared{}, refuse(CodeUsernameDuplicate,
				"duplicate normalized username (rows collide)")
		} else {
			_ = prev
			seenUser[norm] = i
		}
		plan, err := ResolveRowSink(row, sinkTemplate)
		if err != nil {
			return Prepared{}, err
		}
		if plan.Kind == secretsink.KindFile {
			key := plan.SpecKey()
			if prev, ok := seenFile[key]; ok {
				_ = prev
				return Prepared{}, refuse(CodeSinkDuplicateFile,
					"two rows resolve to the same normalized file sink")
			}
			seenFile[key] = i
		}
		rows = append(rows, PreparedRow{
			Index:        i,
			Name:         name,
			Username:     strings.TrimSpace(row.Username),
			NormUsername: norm,
			Sink:         plan,
		})
	}
	prep := Prepared{Rows: rows, SchemaVersion: SchemaVersion}
	prep.Fingerprint = Fingerprint(prep)
	return prep, nil
}
