package managedbots_test

import (
	"testing"

	"tgctl/internal/managedbots"
)

func TestRequireCanManageBotsDenied(t *testing.T) {
	err := managedbots.RequireCanManageBots(managedbots.Manager{CanManageBots: managedbots.CapabilityDenied})
	if managedbots.CodeOf(err) != managedbots.CodeManagerCannotManageBots {
		t.Fatalf("code=%q", managedbots.CodeOf(err))
	}
}

func TestRequireCanManageBotsUnknown(t *testing.T) {
	err := managedbots.RequireCanManageBots(managedbots.Manager{CanManageBots: managedbots.CapabilityUnknown})
	if managedbots.CodeOf(err) != managedbots.CodeManagerCannotManageBots {
		t.Fatalf("code=%q", managedbots.CodeOf(err))
	}
}

func TestRequireCanManageBotsAllowed(t *testing.T) {
	if err := managedbots.RequireCanManageBots(managedbots.Manager{CanManageBots: managedbots.CapabilityAllowed}); err != nil {
		t.Fatal(err)
	}
}

func TestResolveManagerNilUnknown(t *testing.T) {
	m, err := managedbots.ResolveManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.CanManageBots != managedbots.CapabilityUnknown {
		t.Fatalf("cap=%v", m.CanManageBots)
	}
}

func TestResolveManagerFromProbe(t *testing.T) {
	m, err := managedbots.ResolveManager(managedbots.StaticRights{Cap: managedbots.CapabilityDenied})
	if err != nil {
		t.Fatal(err)
	}
	if m.CanManageBots != managedbots.CapabilityDenied {
		t.Fatalf("cap=%v", m.CanManageBots)
	}
	// Caller cannot override probe via string assert — ParseCapability removed.
	if err := managedbots.RequireCanManageBots(m); managedbots.CodeOf(err) != managedbots.CodeManagerCannotManageBots {
		t.Fatalf("denied probe must refuse: %v", err)
	}
}
