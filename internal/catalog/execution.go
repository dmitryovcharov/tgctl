package catalog

import "strings"

// ExecutionStatus is the durable catalog-execution tip status (v1 subset).
type ExecutionStatus string

const (
	StatusUnfinished      ExecutionStatus = "unfinished"
	StatusDialogueUnknown ExecutionStatus = "dialogue_unknown"
	StatusCompleted       ExecutionStatus = "completed"
	StatusFailed          ExecutionStatus = "failed"
)

// ExecutionTip is the durable catalog execution tip used for resume checks.
type ExecutionTip struct {
	ID          string
	Fingerprint string
	SinkPlan    []string
	Status      ExecutionStatus
}

// Store is the catalog-execution tip lookup + remint history surface.
type Store interface {
	UnfinishedTip() (ExecutionTip, bool, error)
	// HasAnyExecution reports whether any durable tip exists (terminal or not).
	HasAnyExecution() (bool, error)
	// PriorSuccessfulUsernames returns normalized usernames with a prior
	// successful mint (created) across durable tips.
	PriorSuccessfulUsernames() (map[string]struct{}, error)
}

// MemStore is an in-memory Store for unit tests.
type MemStore struct {
	Tip              ExecutionTip
	HasTip           bool
	PriorSuccessUser map[string]struct{}
}

// UnfinishedTip implements Store — unfinished / dialogue_unknown tips.
// Unknown non-empty status is surfaced so CheckResume can fail closed.
func (m *MemStore) UnfinishedTip() (ExecutionTip, bool, error) {
	if m == nil || !m.HasTip {
		return ExecutionTip{}, false, nil
	}
	if m.Tip.Status != "" && !knownStatus(m.Tip.Status) {
		return m.Tip, true, nil
	}
	if !m.Tip.Status.isUnfinished() {
		return ExecutionTip{}, false, nil
	}
	return m.Tip, true, nil
}

// HasAnyExecution implements Store.
func (m *MemStore) HasAnyExecution() (bool, error) {
	return m != nil && m.HasTip, nil
}

// PriorSuccessfulUsernames implements Store.
func (m *MemStore) PriorSuccessfulUsernames() (map[string]struct{}, error) {
	if m == nil || m.PriorSuccessUser == nil {
		return map[string]struct{}{}, nil
	}
	out := make(map[string]struct{}, len(m.PriorSuccessUser))
	for u := range m.PriorSuccessUser {
		out[u] = struct{}{}
	}
	return out, nil
}

func (s ExecutionStatus) blocksNewExecution() bool {
	switch s {
	case StatusUnfinished, StatusDialogueUnknown:
		return true
	default:
		return false
	}
}

func (s ExecutionStatus) isUnfinished() bool {
	switch s {
	case StatusUnfinished, StatusDialogueUnknown:
		return true
	default:
		return false
	}
}

// CheckResume enforces Must 2 resume / --new-execution / remint rules.
// Empty store → allow. --new-execution is the Explicit only path to a new
// catalog_execution_id after any prior durable tip (Deny auto-new).
func CheckResume(store Store, prep Prepared, newExecution bool) error {
	if store == nil {
		return nil
	}
	tip, ok, err := store.UnfinishedTip()
	if err != nil {
		return err
	}
	if ok {
		st := tip.Status
		if st == "" {
			st = StatusUnfinished
		}
		if !knownStatus(st) {
			return refuse(CodeTipUnreadable,
				"unknown catalog execution status (unproven mint outcome)")
		}
		if newExecution {
			if st.blocksNewExecution() {
				return refuse(CodeUnfinished,
					"--new-execution denied while unfinished or dialogue_unknown catalog execution exists")
			}
		}
		if st.isUnfinished() && !newExecution {
			want := strings.TrimSpace(prep.Fingerprint)
			got := strings.TrimSpace(tip.Fingerprint)
			if got == "" || want == "" {
				return refuse(CodeTipUnreadable,
					"unfinished catalog tip missing fingerprint (unproven identity)")
			}
			if got != want {
				return refuse(CodeFingerprintMismatch,
					"unfinished catalog execution fingerprint mismatch")
			}
			wantPlan := NormalizedSinkPlan(prep)
			if !sinkPlanEqual(tip.SinkPlan, wantPlan) {
				return refuse(CodeSinkPlanMismatch,
					"unfinished catalog execution normalized sink-plan mismatch")
			}
			// Same unfinished execution resume — remint / new-id guards do not apply.
			return nil
		}
	}

	// No unfinished tip to resume: first run OR allocate a new execution id.
	if !newExecution {
		any, err := store.HasAnyExecution()
		if err != nil {
			return err
		}
		if any {
			return refuse(CodeNewExecutionRequired,
				"--new-execution required to allocate a new catalog_execution_id after a prior execution")
		}
	}
	// Explicit --new-execution (or empty store first run): Deny remint of prior success.
	return refuseRemintOfPriorSuccess(store, prep)
}

func refuseRemintOfPriorSuccess(store Store, prep Prepared) error {
	prior, err := store.PriorSuccessfulUsernames()
	if err != nil {
		return err
	}
	if len(prior) == 0 {
		return nil
	}
	for _, row := range prep.Rows {
		u := strings.TrimSpace(row.NormUsername)
		if u == "" {
			continue
		}
		if _, hit := prior[u]; hit {
			return refuse(CodeRemintDenied,
				"catalog row username has prior successful mint (Must Explicitly exclude from new catalog)")
		}
	}
	return nil
}
