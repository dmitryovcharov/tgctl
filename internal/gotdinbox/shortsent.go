package gotdinbox

import (
	"bytes"
	"errors"
	"fmt"
)

// ShortSentPolicy documents how UpdateShortSentMessage is handled on ExactPin.
//
// On github.com/gotd/td@ExactPin, telegram/updates converts UpdateShortSentMessage
// inside the Manager (convertShortSentMessage → handleUpdates) into a single
// Handler delivery. Product code Must NOT also feed the same RPC result through
// updates/hook.UpdateHook into a second durable-inbox Append (double-apply).
//
// Experimental proof surface: PinSession.ApplyShortSent (real Manager on pin).
// SSOT for live updates: Manager.Handler only.
const ShortSentPolicy = "manager_converts_short_sent;deny_hook_duplicate_apply"

// DenyHookDuplicateInboxApply is the Exact wiring refuse: a second Append with a
// conflicting payload for the same short-sent key Must fail (ErrDuplicate).
// Call after PinSession.ApplyShortSent to prove Hook-style re-apply is rejected.
//
// The Manager payload Must already be persisted under key (or this call Appends it).
// A first-Append ErrDuplicate is accepted only when the existing record matches
// managerPayload — Deny treating a pre-existing conflicting row as Manager proof.
func DenyHookDuplicateInboxApply(inbox Inbox, key UpdateKey, managerPayload, hookPayload []byte) error {
	if err := inbox.Append(key, managerPayload); err != nil {
		if !errors.Is(err, ErrDuplicate) {
			return err
		}
		rec, ok := inbox.Get(key)
		if !ok {
			return errors.New("short_sent_manager_payload_missing_after_duplicate")
		}
		if !bytes.Equal(rec.Payload, managerPayload) {
			return fmt.Errorf("short_sent_manager_payload_mismatch: have=%q want=%q", rec.Payload, managerPayload)
		}
	}
	rec, ok := inbox.Get(key)
	if !ok || !bytes.Equal(rec.Payload, managerPayload) {
		return errors.New("short_sent_manager_payload_not_persisted")
	}
	if err := inbox.Append(key, hookPayload); !errors.Is(err, ErrDuplicate) {
		return errors.New("expected ErrDuplicate on hook-style conflicting append")
	}
	return nil
}
