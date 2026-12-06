package newbot

import "tgctl/internal/dialogue"

// Action is the Resolve decision (no durable write — caller persists on live path).
type Action string

const (
	ActionCreate Action = "create_new"
	ActionResume Action = "resume"
)

// Decision is the fail-closed create/resume outcome.
type Decision struct {
	Action      Action
	OperationID string
	Prepared    Prepared
	Tip         *TipMeta // set on resume
}

// Resolve applies Must 2 resume-key + `--operation-id` SSOT against Store tips.
// dryRun is informational only — Resolve never mutates Store.
func Resolve(store Store, prep Prepared) (Decision, error) {
	if store == nil {
		store = &MemStore{}
	}
	tips, err := store.List()
	if err != nil {
		return Decision{}, err
	}

	byID := map[string]TipMeta{}
	for _, t := range tips {
		byID[t.OperationID] = t
	}

	if prep.OperationID != "" {
		t, ok := byID[prep.OperationID]
		if ok {
			if isTerminal(t.State) {
				return Decision{}, refuse(CodeOperationIDReuse, "operation_id was previously used (including terminal failed/completed)")
			}
			if t.ResumeKey != prep.ResumeKey || !RawArgsMatch(t.RawArgs, prep.RawArgs) {
				return Decision{}, refuse(CodeResumeMismatch, "known operation_id requires Exact raw args + resume key match (Deny flag override)")
			}
			tt := t
			return Decision{Action: ActionResume, OperationID: t.OperationID, Prepared: prep, Tip: &tt}, nil
		}
		// Unknown id — May create with that id only if nothing unfinished/ambiguous blocks.
		if err := refuseIfAnyUnfinished(tips); err != nil {
			return Decision{}, err
		}
		return Decision{Action: ActionCreate, OperationID: prep.OperationID, Prepared: prep}, nil
	}

	// No id: unique unfinished resume-key match → resume; zero → new if clear; many → refuse.
	var matches []TipMeta
	for _, t := range tips {
		if t.ResumeKey == prep.ResumeKey && isUnfinishedOrAmbiguous(t.State) {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 1:
		if matches[0].ResumeKey != prep.ResumeKey || !RawArgsMatch(matches[0].RawArgs, prep.RawArgs) {
			return Decision{}, refuse(CodeResumeMismatch, "resume key match requires Exact raw args")
		}
		tt := matches[0]
		return Decision{Action: ActionResume, OperationID: tt.OperationID, Prepared: prep, Tip: &tt}, nil
	case 0:
		if err := refuseIfAnyUnfinished(tips); err != nil {
			return Decision{}, err
		}
		return Decision{Action: ActionCreate, OperationID: "", Prepared: prep}, nil
	default:
		return Decision{}, refuse(CodeResumeAmbiguous, "multiple unfinished ops match resume key (Deny guessing)")
	}
}

func refuseIfAnyUnfinished(tips []TipMeta) error {
	for _, t := range tips {
		if isUnfinishedOrAmbiguous(t.State) {
			if t.State == dialogue.StateDialogueUnknown {
				return refuse(CodeUnfinished, "dialogue_unknown blocks new operation")
			}
			return refuse(CodeUnfinished, "unfinished operation blocks new create")
		}
	}
	return nil
}
