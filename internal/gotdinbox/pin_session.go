package gotdinbox

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
)

// pinStubAPI is an offline updates.API for ExactPin Manager experiments (no network).
type pinStubAPI struct {
	state tg.UpdatesState
}

func (a *pinStubAPI) UpdatesGetState(context.Context) (*tg.UpdatesState, error) {
	st := a.state
	return &st, nil
}

func (a *pinStubAPI) UpdatesGetDifference(
	context.Context, *tg.UpdatesGetDifferenceRequest,
) (tg.UpdatesDifferenceClass, error) {
	return &tg.UpdatesDifferenceEmpty{Date: a.state.Date, Seq: a.state.Seq}, nil
}

func (a *pinStubAPI) UpdatesGetChannelDifference(
	context.Context, *tg.UpdatesGetChannelDifferenceRequest,
) (tg.UpdatesChannelDifferenceClass, error) {
	return &tg.UpdatesChannelDifferenceEmpty{}, nil
}

// PinSession drives a real updates.Manager on ExactPin with StopOnApplyError,
// durable Inbox append inside Handler, then StateStorage cursor advance.
// This is the experimental proof surface for land-gate (a) — not ApplyGate.
type PinSession struct {
	UserID  int64
	Storage updates.StateStorage
	Inbox   Inbox

	mu      sync.Mutex
	mgr     *updates.Manager
	cancel  context.CancelFunc
	errCh   chan error
	started chan struct{}
	api     *pinStubAPI
}

// StartPinSession boots Manager.Run (Forget=false) with StopOnApplyError=true.
// initialPts is written into Storage before Run.
func StartPinSession(ctx context.Context, userID int64, storage updates.StateStorage, inbox Inbox, initialPts int) (*PinSession, error) {
	if err := RequireStopOnApplyError(ApplyConfig{StopOnApplyError: true}); err != nil {
		return nil, err
	}
	if inbox == nil || storage == nil {
		return nil, errors.New("pin_session_missing_deps")
	}
	if err := storage.SetState(ctx, userID, updates.State{Pts: initialPts, Date: 1}); err != nil {
		return nil, err
	}
	api := &pinStubAPI{state: tg.UpdatesState{Pts: initialPts, Date: 1}}
	s := &PinSession{
		UserID:  userID,
		Storage: storage,
		Inbox:   inbox,
		api:     api,
		errCh:   make(chan error, 1),
		started: make(chan struct{}),
	}
	handler := telegram.UpdateHandlerFunc(func(ctx context.Context, u tg.UpdatesClass) error {
		key, payload := inboxKeyPayload(u)
		return s.Inbox.Append(key, payload)
	})
	s.mgr = updates.New(updates.Config{
		Handler:          handler,
		Storage:          storage,
		StopOnApplyError: true,
	})
	runCtx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go func() {
		s.errCh <- s.mgr.Run(runCtx, api, userID, updates.AuthOptions{
			Forget:  false,
			OnStart: func(context.Context) { close(s.started) },
		})
	}()
	select {
	case <-s.started:
		return s, nil
	case err := <-s.errCh:
		cancel()
		return nil, fmt.Errorf("pin_session_run: %w", err)
	case <-ctx.Done():
		cancel()
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		cancel()
		return nil, errors.New("pin_session_start_timeout")
	}
}

func inboxKeyPayload(u tg.UpdatesClass) (UpdateKey, []byte) {
	switch x := u.(type) {
	case *tg.Updates:
		// ExactPin applyPts dispatches ShortSent convert as Updates wrapping
		// UpdateNewMessage{MessageEmpty} (not UpdateShort). Key that path stably.
		if len(x.Updates) == 1 {
			if nm, ok := x.Updates[0].(*tg.UpdateNewMessage); ok {
				if _, empty := nm.Message.(*tg.MessageEmpty); empty {
					return UpdateKey("short-sent"), []byte("short")
				}
			}
		}
		return UpdateKey(fmt.Sprintf("updates:n=%d", len(x.Updates))), []byte("updates")
	case *tg.UpdateShort:
		if nm, ok := x.Update.(*tg.UpdateNewMessage); ok {
			if _, empty := nm.Message.(*tg.MessageEmpty); empty {
				return UpdateKey("short-sent"), []byte("short")
			}
		}
		return UpdateKey(fmt.Sprintf("%T", x.Update)), []byte("short")
	default:
		return UpdateKey(fmt.Sprintf("%T", u)), []byte(fmt.Sprintf("%T", u))
	}
}

// ApplyPtsUpdate feeds a live pts update through Manager.Handle and waits until
// Storage pts reaches wantPts (handler durable-append precedes that checkpoint).
func (s *PinSession) ApplyPtsUpdate(ctx context.Context, wantPts int) error {
	s.mu.Lock()
	mgr := s.mgr
	s.mu.Unlock()
	if mgr == nil {
		return errors.New("pin_session_not_started")
	}
	upd := &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateDeleteMessages{Messages: []int{1}, Pts: wantPts, PtsCount: 1},
		},
		Date: 1,
	}
	if err := mgr.Handle(ctx, upd); err != nil {
		return err
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st, ok, err := s.Storage.GetState(ctx, s.UserID)
		if err != nil {
			return err
		}
		if ok && st.Pts == wantPts {
			if _, has := s.Inbox.Get("updates:n=1"); !has && len(s.Inbox.Pending()) == 0 {
				return fmt.Errorf("cursor_advanced_without_inbox pts=%d", wantPts)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	st, ok, _ := s.Storage.GetState(ctx, s.UserID)
	return fmt.Errorf("cursor_not_advanced: ok=%v pts=%v want=%d inbox_pending=%d", ok, st.Pts, wantPts, len(s.Inbox.Pending()))
}

// ApplyShortSent feeds UpdateShortSentMessage through Manager (single convert path).
// Handler Append uses Exact key "short-sent".
func (s *PinSession) ApplyShortSent(ctx context.Context, id, pts int) error {
	s.mu.Lock()
	mgr := s.mgr
	s.mu.Unlock()
	if mgr == nil {
		return errors.New("pin_session_not_started")
	}
	short := &tg.UpdateShortSentMessage{ID: id, Pts: pts, PtsCount: 1, Date: 1}
	if err := mgr.Handle(ctx, short); err != nil {
		return err
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := s.Inbox.Get("short-sent"); ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	return errors.New("short_sent_not_applied")
}

// Close stops Manager.Run.
func (s *PinSession) Close() error {
	if s.cancel != nil {
		s.cancel()
	}
	select {
	case err := <-s.errCh:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("pin_session_close_timeout")
	}
}

// HandlerErrorProbe starts a session whose Handler always fails — pts Must not advance.
func HandlerErrorProbe(ctx context.Context, userID int64, storage updates.StateStorage, initialPts int) error {
	if err := storage.SetState(ctx, userID, updates.State{Pts: initialPts, Date: 1}); err != nil {
		return err
	}
	api := &pinStubAPI{state: tg.UpdatesState{Pts: initialPts, Date: 1}}
	handler := telegram.UpdateHandlerFunc(func(context.Context, tg.UpdatesClass) error {
		return errors.New("handler_boom")
	})
	mgr := updates.New(updates.Config{
		Handler:          handler,
		Storage:          storage,
		StopOnApplyError: true,
	})
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- mgr.Run(runCtx, api, userID, updates.AuthOptions{
			OnStart: func(context.Context) { close(started) },
		})
	}()
	select {
	case <-started:
	case err := <-errCh:
		return fmt.Errorf("run: %w", err)
	case <-time.After(5 * time.Second):
		return errors.New("start_timeout")
	}
	_ = mgr.Handle(ctx, &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateDeleteMessages{Messages: []int{1}, Pts: initialPts + 1, PtsCount: 1},
		},
		Date: 1,
	})
	select {
	case <-errCh:
	case <-time.After(5 * time.Second):
		return errors.New("expected_stop_on_apply_error")
	}
	st, ok, err := storage.GetState(ctx, userID)
	if err != nil || !ok {
		return fmt.Errorf("state: ok=%v err=%v", ok, err)
	}
	if st.Pts != initialPts {
		return fmt.Errorf("pts_advanced_on_handler_error: %d", st.Pts)
	}
	return nil
}
