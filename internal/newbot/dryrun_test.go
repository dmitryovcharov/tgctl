package newbot_test

import (
	"strings"
	"testing"

	"tgctl/internal/newbot"
)

func TestDryRunPlanBareValidates(t *testing.T) {
	plan, err := newbot.DryRunPlan(&newbot.MemStore{}, newbot.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan, "validate_bare_empty") {
		t.Fatalf("plan=%q", plan)
	}
}

func TestDryRunPlanWithFlagsValidatesUsername(t *testing.T) {
	_, err := newbot.DryRunPlan(&newbot.MemStore{}, newbot.Request{
		Name: "n", Username: "nbot", Sink: "stdout-json",
	})
	if newbot.CodeOf(err) != newbot.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", newbot.CodeOf(err), err)
	}
}
