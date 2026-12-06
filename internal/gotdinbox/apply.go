package gotdinbox

import (
	"errors"
	"fmt"
)

// ErrStopOnApplyRequired is returned when StopOnApplyError is not enabled.
var ErrStopOnApplyRequired = errors.New("stop_on_apply_error_required")

// ErrCursorWithoutInbox is returned when ack is attempted without a durable append.
var ErrCursorWithoutInbox = errors.New("cursor_without_inbox")

// ErrProcessBeforeInbox is returned when process runs without a durable record.
var ErrProcessBeforeInbox = errors.New("process_before_inbox")

// Cursor is the gotd-equivalent checkpoint (pts/qts/seq stand-in for the spike).
type Cursor struct {
	Pts int
}

// ApplyConfig mirrors the gotd updates.Config knobs this spike cares about.
type ApplyConfig struct {
	// StopOnApplyError must be true for the land-gate (a) order (gotd Config.StopOnApplyError).
	StopOnApplyError bool
}

// RequireStopOnApplyError fails closed unless the pin is configured for durable apply.
func RequireStopOnApplyError(cfg ApplyConfig) error {
	if !cfg.StopOnApplyError {
		return ErrStopOnApplyRequired
	}
	return nil
}

// ApplyGate is the product inbox→process pipeline helper (idempotent consumer side).
// Pin-level experimental proof of handler→cursor on gotd is PinSession (Manager),
// not ApplyGate — Deny treating ApplyOne as gotd Manager evidence.
type ApplyGate struct {
	Cfg    ApplyConfig
	Inbox  Inbox
	Cursor Cursor
}

// HandleReceive is the updates Handler body: durable append only (Deny business process here).
func (g *ApplyGate) HandleReceive(key UpdateKey, payload []byte) error {
	if err := RequireStopOnApplyError(g.Cfg); err != nil {
		return err
	}
	return g.Inbox.Append(key, payload)
}

// AckCursor advances the checkpoint only after a durable record exists (gotd: after Handler nil).
func (g *ApplyGate) AckCursor(key UpdateKey, nextPts int) error {
	if err := RequireStopOnApplyError(g.Cfg); err != nil {
		return err
	}
	if _, ok := g.Inbox.Get(key); !ok {
		return ErrCursorWithoutInbox
	}
	if nextPts <= g.Cursor.Pts {
		return fmt.Errorf("pts_not_advancing: have=%d next=%d", g.Cursor.Pts, nextPts)
	}
	g.Cursor.Pts = nextPts
	return nil
}

// ProcessPending runs idempotent work only for durable pending rows (after cursor may have moved).
func (g *ApplyGate) ProcessPending(fn func(Record) error) error {
	for _, r := range g.Inbox.Pending() {
		if _, ok := g.Inbox.Get(r.Key); !ok {
			return ErrProcessBeforeInbox
		}
		if err := fn(r); err != nil {
			return err
		}
		if err := g.Inbox.MarkDone(r.Key); err != nil {
			return err
		}
	}
	return nil
}

// ApplyOne runs durable append → local cursor ack → process for Inbox unit tests.
// Land-gate (a) on the Exact gotd pin is proven by PinSession.ApplyPtsUpdate.
func (g *ApplyGate) ApplyOne(key UpdateKey, payload []byte, nextPts int, process func(Record) error) error {
	if err := g.HandleReceive(key, payload); err != nil {
		return err
	}
	if err := g.AckCursor(key, nextPts); err != nil {
		return err
	}
	return g.ProcessPending(process)
}
