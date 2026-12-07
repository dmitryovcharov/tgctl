package managedbots_test

import (
	"testing"

	"tgctl/internal/managedbots"
)

func TestValidateNameMissing(t *testing.T) {
	err := managedbots.ValidateName("  ")
	if managedbots.CodeOf(err) != managedbots.CodeMissingName {
		t.Fatalf("code=%q", managedbots.CodeOf(err))
	}
}

func TestValidateUsernameMissing(t *testing.T) {
	err := managedbots.ValidateUsername("")
	if managedbots.CodeOf(err) != managedbots.CodeMissingUsername {
		t.Fatalf("code=%q", managedbots.CodeOf(err))
	}
}

func TestValidateUsernameInvalid(t *testing.T) {
	err := managedbots.ValidateUsername("nbot") // too short / bad
	if managedbots.CodeOf(err) != managedbots.CodeUsernameInvalid {
		t.Fatalf("code=%q err=%v", managedbots.CodeOf(err), err)
	}
}

func TestDryRunPlanDeterministic(t *testing.T) {
	req := managedbots.Request{
		Name:     "Demo",
		Username: "DemoManagedBot",
		Manager:  managedbots.Manager{CanManageBots: managedbots.CapabilityAllowed},
	}
	a, err := managedbots.DryRunPlan(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := managedbots.DryRunPlan(req)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("not deterministic:\n%s\n%s", a, b)
	}
}
