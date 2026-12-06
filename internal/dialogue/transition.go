package dialogue

// allowed[from][to] documents Exact v1 edges (see docs/telegram-dialogue-state.md).
var allowed = map[State]map[State]struct{}{
	StateIdle: {
		StateSendPending: {},
	},
	StateSendPending: {
		StateAwaitName:       {},
		StateAwaitUsername:   {},
		StatePendingResult:   {},
		StateDialogueUnknown: {},
		StateFailed:          {},
	},
	StateAwaitName: {
		StateAwaitUsername:   {},
		StateDialogueUnknown: {},
		StateFailed:          {},
	},
	StateAwaitUsername: {
		StatePendingResult:   {},
		StateDialogueUnknown: {},
		StateFailed:          {},
	},
	StatePendingResult: {
		StateCompleted:       {},
		StateDialogueUnknown: {},
	},
	StateDialogueUnknown: {
		StateFailed:    {},
		StateCompleted: {},
	},
}

// CanTransition reports whether from→to is an Exact documented edge.
func CanTransition(from, to State) bool {
	if _, ok := ExactStates[from]; !ok {
		return false
	}
	if _, ok := ExactStates[to]; !ok {
		return false
	}
	next, ok := allowed[from]
	if !ok {
		return false
	}
	_, ok = next[to]
	return ok
}
