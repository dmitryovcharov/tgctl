package dialogue

import (
	"sync"

	"tgctl/internal/gotdinbox"
)

// RandomIDMap persists random_id→message_id for send reconciliation.
type RandomIDMap struct {
	mu   sync.Mutex
	byID map[int64]int
}

// NewRandomIDMap returns an empty map.
func NewRandomIDMap() *RandomIDMap {
	return &RandomIDMap{byID: map[int64]int{}}
}

// Put stores a mapping (idempotent for same pair).
func (m *RandomIDMap) Put(randomID int64, messageID int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byID[randomID] = messageID
}

// Get returns a stored message id.
func (m *RandomIDMap) Get(randomID int64) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byID[randomID]
	return id, ok
}

// InboxPipeline is the product bridge over the Closed spike ApplyGate contract.
type InboxPipeline struct {
	Gate *gotdinbox.ApplyGate
	IDs  *RandomIDMap
}

// NewInboxPipeline requires StopOnApplyError=true (Closed spike land gate).
func NewInboxPipeline(inbox gotdinbox.Inbox, ids *RandomIDMap) (*InboxPipeline, error) {
	cfg := gotdinbox.ApplyConfig{StopOnApplyError: true}
	if err := gotdinbox.RequireStopOnApplyError(cfg); err != nil {
		return nil, err
	}
	if ids == nil {
		ids = NewRandomIDMap()
	}
	return &InboxPipeline{
		Gate: &gotdinbox.ApplyGate{Cfg: cfg, Inbox: inbox},
		IDs:  ids,
	}, nil
}

// RequireProductStopOnApply refuses product updates config without the spike gate.
func RequireProductStopOnApply(cfg gotdinbox.ApplyConfig) error {
	return gotdinbox.RequireStopOnApplyError(cfg)
}

// ReceiveThenCursor runs Append then cursor ack (Deny cursor without inbox).
func (p *InboxPipeline) ReceiveThenCursor(key gotdinbox.UpdateKey, payload []byte, nextPts int) error {
	if err := p.Gate.HandleReceive(key, payload); err != nil {
		return err
	}
	return p.Gate.AckCursor(key, nextPts)
}

// BotFatherPrivateUpdateTypes documents the v1 private-chat update set for bind.
// Bind Must use peer + message IDs — Deny text-only.
var BotFatherPrivateUpdateTypes = []string{
	"updateNewMessage",
	"updateEditMessage",
	"updateShortSentMessage", // reconstructed via RPC middleware — Deny UpdateHook dup
}

// RefuseUpdateHookDoubleApply Denies a second durable-append path for the same
// ShortSent/RPC UpdatesClass via updates/hook.UpdateHook (Closed spike contract).
func RefuseUpdateHookDoubleApply(managerPath, hookPath bool) error {
	if managerPath && hookPath {
		return refuse(CodeUpdateHookDup, "ShortSent Must not also durable-append via UpdateHook")
	}
	return nil
}
