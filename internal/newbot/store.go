package newbot

import "tgctl/internal/dialogue"

// TipMeta is the resume-facing snapshot of one operation journal tip.
type TipMeta struct {
	OperationID string
	State       dialogue.State
	RawArgs     map[string]string
	ResumeKey   string
	Sink        string
}

// Store lists known operation tips (read-only for dry-run / Resolve).
type Store interface {
	List() ([]TipMeta, error)
}

// MemStore is an in-memory Store for tests and empty dry-run defaults.
type MemStore struct {
	Tips []TipMeta
}

// List returns a copy of tips.
func (m *MemStore) List() ([]TipMeta, error) {
	out := make([]TipMeta, len(m.Tips))
	copy(out, m.Tips)
	return out, nil
}

func isTerminal(s dialogue.State) bool {
	return s == dialogue.StateCompleted || s == dialogue.StateFailed
}

func isUnfinishedOrAmbiguous(s dialogue.State) bool {
	switch s {
	case dialogue.StateCompleted, dialogue.StateFailed:
		return false
	default:
		// idle/send_pending/await_*/pending_result/dialogue_unknown
		return true
	}
}
