package broadcast

import (
	"os"
	"strings"

	"tgctl/internal/catalog"
	"tgctl/internal/secretsink"
)

// BindRequest is the catalog-bound token surface (Outcome: catalog bot tokens).
// Bare --token without catalog_execution_id is Exact catalog_token_unbound.
type BindRequest struct {
	CatalogExecutionID string
	Bot                string // catalog username
	Token              string // optional; when set Must Exact-match catalog token
}

// ResolveCatalogToken loads the Closed mint tip and returns the bound bot token.
func ResolveCatalogToken(cwd string, req BindRequest) (token string, tipID string, err error) {
	execID := strings.TrimSpace(req.CatalogExecutionID)
	bot := strings.TrimSpace(req.Bot)
	callerTok := strings.TrimSpace(req.Token)

	if execID == "" {
		if callerTok != "" {
			return "", "", refuse(CodeCatalogTokenUnbound,
				"broadcast --token requires --catalog-execution-id bind to Closed mint catalog")
		}
		return "", "", refuse(CodeMissingCatalogExecution, "broadcast --catalog-execution-id required")
	}
	if bot == "" {
		return "", "", refuse(CodeMissingCatalogBot, "broadcast --bot (catalog username) required")
	}

	store, err := catalog.OpenDirStore(cwd)
	if err != nil {
		return "", "", refuse(CodeCatalogExecutionUnknown, "catalog store unavailable")
	}
	tip, err := store.LoadTip(execID)
	if err != nil {
		// Map tip-unreadable / missing → catalog_execution_unknown for broadcast bind.
		return "", "", refuse(CodeCatalogExecutionUnknown, "catalog execution tip not found or unreadable")
	}
	// Requires Closed mint catalog — Deny unfinished / dialogue_unknown / failed
	// tips authorizing broadcast (Outcome: after Closed mint catalog).
	if tip.Status != catalog.StatusCompleted {
		return "", "", refuse(CodeCatalogExecutionNotClosed,
			"broadcast requires completed catalog_execution_id (Closed mint)")
	}

	idx := -1
	for i, u := range tip.Usernames {
		if strings.EqualFold(strings.TrimSpace(u), bot) || strings.TrimSpace(u) == bot {
			idx = i
			bot = strings.TrimSpace(u) // canonical tip username
			break
		}
	}
	if idx < 0 {
		return "", "", refuse(CodeCatalogBotUnknown, "bot username not in catalog execution")
	}

	resolved := ""
	if tip.BotTokens != nil {
		resolved = strings.TrimSpace(tip.BotTokens[bot])
	}
	if resolved == "" {
		for _, row := range tip.AggregateDraft {
			if strings.TrimSpace(row.Username) == bot && strings.TrimSpace(row.Token) != "" {
				resolved = strings.TrimSpace(row.Token)
				break
			}
		}
	}
	if resolved == "" && idx < len(tip.SinkPlan) {
		sink := tip.SinkPlan[idx]
		if strings.HasPrefix(sink, "file:") {
			path := strings.TrimPrefix(sink, "file:")
			raw, rerr := os.ReadFile(path)
			if rerr == nil {
				if res, perr := secretsink.ParseResult(raw); perr == nil {
					if strings.TrimSpace(res.Username) == bot || strings.EqualFold(res.Username, bot) {
						resolved = strings.TrimSpace(res.Token)
					}
				}
			}
		}
	}
	if resolved == "" {
		return "", "", refuse(CodeCatalogTokenUnavailable,
			"catalog bot token not durable on tip or file sink")
	}
	if err := ValidateToken(resolved); err != nil {
		return "", "", err
	}
	if callerTok != "" && callerTok != resolved {
		return "", "", refuse(CodeCatalogTokenMismatch,
			"--token does not match catalog-bound bot token")
	}
	return resolved, tip.ID, nil
}
