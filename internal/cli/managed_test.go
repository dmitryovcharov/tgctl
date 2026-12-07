package cli_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"tgctl/internal/cli"
	"tgctl/internal/managedbots"
)

func TestManagedCannotManageRefused(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityDenied})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--username", "DemoManagedBot",
			"--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeManagerCannotManageBots)
}

func TestManagedCapabilityUnknownRefused(t *testing.T) {
	cli.SetTestManagerRights(nil) // no probe → unknown
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--username", "DemoManagedBot",
			"--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeManagerCannotManageBots)
}

func TestManagedSelfAssertCapabilityRefused(t *testing.T) {
	// Wire_repro: --can-manage-bots true with manager lacking rights.
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityDenied})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Test", "--username", "TestManagedBot",
			"--can-manage-bots", "true", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeManagerCapabilitySelfAssert)
}

func TestManagedSelfAssertTrueEvenWithAllowedProbeRefused(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityAllowed})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--username", "DemoManagedBot",
			"--can-manage-bots", "true", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeManagerCapabilitySelfAssert)
}

func TestManagedMissingNameRefused(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityAllowed})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--username", "DemoManagedBot", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d", code)
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeMissingName)
}

func TestManagedMissingUsernameRefused(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityAllowed})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d", code)
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeMissingUsername)
}

func TestManagedInvalidUsernameRefused(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityAllowed})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--username", "nbot", "--dry-run", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeUsernameInvalid)
}

func TestManagedDryRunNoMTProto(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityAllowed})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	managedbots.ResetCreateCallCount()
	var out, errBuf bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--username", "DemoManagedBot",
			"--dry-run", "--json"},
		cli.Streams{Out: &out, Err: &errBuf},
	)
	if code != 0 {
		t.Fatalf("exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	if managedbots.CreateCallCount.Load() != 0 {
		t.Fatalf("dry-run MTProto probe=%d", managedbots.CreateCallCount.Load())
	}
	var env map[string]any
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env["code"] != managedbots.CodeDryRunPlan {
		t.Fatalf("env=%v", env)
	}
}

func TestManagedLiveNotImplemented(t *testing.T) {
	cli.SetTestManagerRights(managedbots.StaticRights{Cap: managedbots.CapabilityAllowed})
	t.Cleanup(func() { cli.SetTestManagerRights(nil) })
	managedbots.ResetCreateCallCount()
	var out bytes.Buffer
	code := cli.ExecuteExit(
		[]string{"managed", "create", "--name", "Demo", "--username", "DemoManagedBot", "--json"},
		cli.Streams{Out: &out},
	)
	if code != 2 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	assertManagedCode(t, out.Bytes(), managedbots.CodeNotImplemented)
}

func TestManagedSubcommandPresent(t *testing.T) {
	root := cli.NewRoot()
	found := false
	for _, c := range root.Commands() {
		if c.Name() == "managed" {
			found = true
			hasCreate := false
			for _, sub := range c.Commands() {
				if sub.Name() == "create" {
					hasCreate = true
				}
			}
			if !hasCreate {
				t.Fatal("managed missing create")
			}
		}
	}
	if !found {
		t.Fatal("root missing Explicit managed command")
	}
}

func TestManagedDistinctFromBotFather(t *testing.T) {
	root := cli.NewRoot()
	for _, c := range root.Commands() {
		if c.Name() != "bot" {
			continue
		}
		for _, sub := range c.Commands() {
			if sub.Name() == "managed" {
				t.Fatal("managed folded under bot")
			}
		}
	}
}

func assertManagedCode(t *testing.T, raw []byte, want string) {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("json: %v raw=%s", err, raw)
	}
	if env["code"] != want {
		t.Fatalf("code=%v want=%s env=%v", env["code"], want, env)
	}
}
