package managedbots

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"

	"tgctl/internal/newbot"
)

// Request is the local bind surface for managed create (dry-run + live gate).
type Request struct {
	Name     string
	Username string
	Manager  Manager
}

// Plan is the dry-run transcript — Deny MTProto create.
type Plan struct {
	Command  string `json:"command"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

// CreateCallCount increments when live MTProto create would run.
// Dry-run Must leave this at zero (Must 3).
var CreateCallCount atomic.Uint64

// ResetCreateCallCount clears the dry-run mutate probe (tests).
func ResetCreateCallCount() { CreateCallCount.Store(0) }

// NoteCreateAttempt records that live create path was entered.
func NoteCreateAttempt() { CreateCallCount.Add(1) }

// Prepare validates name/username + manager capability (Must 2) fail-closed.
func Prepare(req Request) error {
	if err := ValidateName(req.Name); err != nil {
		return err
	}
	if err := ValidateUsername(req.Username); err != nil {
		return err
	}
	if err := RequireCanManageBots(req.Manager); err != nil {
		return err
	}
	return nil
}

// DryRunPlan builds a deterministic plan after Prepare (Must 3 — no MTProto).
func DryRunPlan(req Request) (string, error) {
	if err := Prepare(req); err != nil {
		return "", err
	}
	p := Plan{
		Command:  "managed create",
		Name:     strings.TrimSpace(req.Name),
		Username: newbot.NormalizeUsername(req.Username),
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("%s: marshal plan", CodeInvalidArgs)
	}
	return string(raw), nil
}
