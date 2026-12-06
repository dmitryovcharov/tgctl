package gotdinbox_test

import (
	"strings"
	"testing"

	"tgctl/internal/gotdinbox"
)

func TestDenyHookDuplicate_RequiresManagerPayloadPersisted(t *testing.T) {
	inbox := gotdinbox.NewMemInbox()
	if err := inbox.Append("short-sent", []byte("pre-existing-conflict")); err != nil {
		t.Fatal(err)
	}
	err := gotdinbox.DenyHookDuplicateInboxApply(inbox, "short-sent", []byte("manager"), []byte("hook"))
	if err == nil || !strings.Contains(err.Error(), "short_sent_manager_payload_mismatch") {
		t.Fatalf("want manager payload mismatch refuse, got %v", err)
	}
}

func TestDenyHookDuplicate_AcceptsMatchingManagerThenRefusesHook(t *testing.T) {
	inbox := gotdinbox.NewMemInbox()
	if err := inbox.Append("short-sent", []byte("manager")); err != nil {
		t.Fatal(err)
	}
	if err := gotdinbox.DenyHookDuplicateInboxApply(inbox, "short-sent", []byte("manager"), []byte("hook")); err != nil {
		t.Fatal(err)
	}
}
