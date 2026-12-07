package broadcast

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Request is the local bind surface for broadcast send (dry-run + live gate).
// Token Must come from Closed mint catalog bind (Outcome).
type Request struct {
	CatalogExecutionID string
	Bot                string
	Token              string // optional caller verify; resolved from catalog when empty
	Dests              []string
	Text               string
	Cwd                string // for catalog tip lookup
}

// PlanRow is one deterministic dry-run destination line (no secrets).
type PlanRow struct {
	Index int    `json:"index"`
	Dest  string `json:"dest"`
}

// Plan is the dry-run transcript — Deny embedding the bot token.
type Plan struct {
	Command            string    `json:"command"`
	CatalogExecutionID string    `json:"catalog_execution_id"`
	Bot                string    `json:"bot"`
	DestCount          int       `json:"dest_count"`
	TextBytes          int       `json:"text_bytes"`
	TokenRedact        string    `json:"token"` // Exact redacted marker
	Rows               []PlanRow `json:"rows"`
}

// Prepare validates dest/text and resolves catalog-bound token (Must 2 + Outcome).
func Prepare(req *Request) error {
	if req == nil {
		return refuse(CodeInvalidArgs, "broadcast request required")
	}
	if err := ValidateDests(req.Dests); err != nil {
		return err
	}
	if err := ValidateText(req.Text); err != nil {
		return err
	}
	tok, tipID, err := ResolveCatalogToken(req.Cwd, BindRequest{
		CatalogExecutionID: req.CatalogExecutionID,
		Bot:                req.Bot,
		Token:              req.Token,
	})
	if err != nil {
		return err
	}
	req.Token = tok
	req.CatalogExecutionID = tipID
	req.Bot = strings.TrimSpace(req.Bot)
	return nil
}

// DryRunPlan builds a deterministic plan after Prepare (Must 3 — no Bot API).
func DryRunPlan(req Request) (string, error) {
	cp := req
	if err := Prepare(&cp); err != nil {
		return "", err
	}
	dests := normalizeDestOrder(cp.Dests)
	rows := make([]PlanRow, 0, len(dests))
	for i, d := range dests {
		rows = append(rows, PlanRow{Index: i, Dest: d})
	}
	p := Plan{
		Command:            "broadcast send",
		CatalogExecutionID: cp.CatalogExecutionID,
		Bot:                cp.Bot,
		DestCount:          len(dests),
		TextBytes:          len([]byte(cp.Text)),
		TokenRedact:        "[redacted]",
		Rows:               rows,
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("%s: marshal plan", CodeInvalidArgs)
	}
	return string(raw), nil
}

func normalizeDestOrder(dests []string) []string {
	out := make([]string, 0, len(dests))
	seen := map[string]struct{}{}
	for _, d := range dests {
		d = strings.TrimSpace(d)
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out
}
