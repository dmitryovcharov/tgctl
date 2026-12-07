package gotdinbox

import (
	"errors"
	"sync"
)

// ErrDuplicate is returned when Append sees an existing UpdateKey (idempotent no-op path).
var ErrDuplicate = errors.New("durable_inbox_duplicate")

// ErrNotFound is returned when MarkDone cannot find the key.
var ErrNotFound = errors.New("durable_inbox_missing")

// UpdateKey is the idempotency key for one received update batch.
type UpdateKey string

// Record is one durable inbox row.
type Record struct {
	Key     UpdateKey
	Payload []byte
	Done    bool
}

// Inbox is the durable receive buffer that Must precede cursor advance.
type Inbox interface {
	Append(key UpdateKey, payload []byte) error
	Get(key UpdateKey) (Record, bool)
	MarkDone(key UpdateKey) error
	Pending() []Record
}

// MemInbox is an in-memory durable inbox for spike tests (not production storage).
type MemInbox struct {
	mu    sync.Mutex
	byKey map[UpdateKey]Record
	order []UpdateKey
}

// NewMemInbox returns an empty memory inbox.
func NewMemInbox() *MemInbox {
	return &MemInbox{byKey: make(map[UpdateKey]Record)}
}

// Append stores payload under key. Duplicate key with same payload → idempotent OK.
// Duplicate key with different payload → ErrDuplicate (non-idempotent collision).
func (m *MemInbox) Append(key UpdateKey, payload []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key == "" {
		return errors.New("empty_update_key")
	}
	if prev, ok := m.byKey[key]; ok {
		if string(prev.Payload) == string(payload) {
			return nil // idempotent redelivery
		}
		return ErrDuplicate
	}
	m.byKey[key] = Record{Key: key, Payload: append([]byte(nil), payload...), Done: false}
	m.order = append(m.order, key)
	return nil
}

// Get returns a record by key.
func (m *MemInbox) Get(key UpdateKey) (Record, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.byKey[key]
	return r, ok
}

// MarkDone marks a record processed (after cursor advance + idempotent work).
func (m *MemInbox) MarkDone(key UpdateKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.byKey[key]
	if !ok {
		return ErrNotFound
	}
	r.Done = true
	m.byKey[key] = r
	return nil
}

// Pending returns not-done records in append order.
func (m *MemInbox) Pending() []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Record, 0, len(m.order))
	for _, k := range m.order {
		r := m.byKey[k]
		if !r.Done {
			out = append(out, r)
		}
	}
	return out
}
