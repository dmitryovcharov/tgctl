package gotdinbox

import (
	"errors"
	"testing"
)

func TestRequireStopOnApplyError(t *testing.T) {
	if err := RequireStopOnApplyError(ApplyConfig{StopOnApplyError: false}); !errors.Is(err, ErrStopOnApplyRequired) {
		t.Fatalf("want ErrStopOnApplyRequired, got %v", err)
	}
	if err := RequireStopOnApplyError(ApplyConfig{StopOnApplyError: true}); err != nil {
		t.Fatal(err)
	}
}

func TestHandlerWithoutAppendRefusesAck(t *testing.T) {
	g := &ApplyGate{Cfg: ApplyConfig{StopOnApplyError: true}, Inbox: NewMemInbox()}
	if err := g.AckCursor("k1", 1); !errors.Is(err, ErrCursorWithoutInbox) {
		t.Fatalf("want ErrCursorWithoutInbox, got %v", err)
	}
}

func TestAppendFailBlocksCursor(t *testing.T) {
	g := &ApplyGate{
		Cfg:   ApplyConfig{StopOnApplyError: true},
		Inbox: &failAppendInbox{err: errors.New("disk_full")},
	}
	if err := g.HandleReceive("k2", []byte("x")); err == nil {
		t.Fatal("expected append failure")
	}
	if err := g.AckCursor("k2", 1); !errors.Is(err, ErrCursorWithoutInbox) {
		t.Fatalf("cursor must not advance without durable row, got %v", err)
	}
	if g.Cursor.Pts != 0 {
		t.Fatalf("pts=%d", g.Cursor.Pts)
	}
}

type failAppendInbox struct {
	err error
}

func (f *failAppendInbox) Append(UpdateKey, []byte) error { return f.err }
func (f *failAppendInbox) Get(UpdateKey) (Record, bool)   { return Record{}, false }
func (f *failAppendInbox) MarkDone(UpdateKey) error       { return ErrNotFound }
func (f *failAppendInbox) Pending() []Record              { return nil }

func TestRedeliveryIdempotent(t *testing.T) {
	inbox := NewMemInbox()
	g := &ApplyGate{Cfg: ApplyConfig{StopOnApplyError: true}, Inbox: inbox}
	key := UpdateKey("pts:10")
	payload := []byte("upd")
	if err := g.HandleReceive(key, payload); err != nil {
		t.Fatal(err)
	}
	// Crash before AckCursor — redelivery of same key+payload must succeed.
	if err := g.HandleReceive(key, payload); err != nil {
		t.Fatalf("idempotent redelivery: %v", err)
	}
	if err := g.HandleReceive(key, []byte("other")); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("want ErrDuplicate on conflicting payload, got %v", err)
	}
	n := 0
	if err := g.ApplyOne(key, payload, 10, func(r Record) error {
		n++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// ApplyOne Append is idempotent; process once.
	if n != 1 {
		t.Fatalf("process count=%d", n)
	}
	if err := g.ProcessPending(func(Record) error {
		t.Fatal("should be empty after done")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestProcessAfterInboxOnly(t *testing.T) {
	g := &ApplyGate{Cfg: ApplyConfig{StopOnApplyError: true}, Inbox: NewMemInbox()}
	processed := false
	err := g.ProcessPending(func(Record) error {
		processed = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if processed {
		t.Fatal("process must not run without durable rows")
	}
	if err := g.ApplyOne("k", []byte("p"), 3, func(Record) error {
		processed = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !processed || g.Cursor.Pts != 3 {
		t.Fatalf("processed=%v pts=%d", processed, g.Cursor.Pts)
	}
}

func TestLandGateOrderA(t *testing.T) {
	g := &ApplyGate{Cfg: ApplyConfig{StopOnApplyError: true}, Inbox: NewMemInbox()}
	steps := []string{}
	key := UpdateKey("u1")
	if err := g.HandleReceive(key, []byte("body")); err != nil {
		t.Fatal(err)
	}
	steps = append(steps, "inbox")
	if err := g.AckCursor(key, 1); err != nil {
		t.Fatal(err)
	}
	steps = append(steps, "cursor")
	if err := g.ProcessPending(func(Record) error {
		steps = append(steps, "process")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"inbox", "cursor", "process"}
	if len(steps) != 3 || steps[0] != want[0] || steps[1] != want[1] || steps[2] != want[2] {
		t.Fatalf("order=%v want %v", steps, want)
	}
}
