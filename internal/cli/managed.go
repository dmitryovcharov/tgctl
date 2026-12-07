package cli

import (
	"tgctl/internal/envelope"
	"tgctl/internal/managedbots"

	"github.com/spf13/cobra"
)

// testManagerRights, when non-nil, proves can_manage_bots for tests.
// Production path without inject → CapabilityUnknown → Exact refuse
// (Deny caller --can-manage-bots self-assertion as proof).
var testManagerRights managedbots.RightsSource

// SetTestManagerRights injects a RightsSource for tests (nil clears).
func SetTestManagerRights(src managedbots.RightsSource) {
	testManagerRights = src
}

func newManagedCmd(s Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "managed",
		Short: "Managed bots MTProto path (official bots.createBot)",
		Long:  "Explicit managed-bots create — Distinct from BotFather dialogue / bot create.",
	}
	cmd.AddCommand(newManagedCreateCmd(s))
	return cmd
}

func newManagedCreateCmd(s Streams) *cobra.Command {
	var (
		name       string
		username   string
		capability string // trap: any use → Exact self-assert refuse
		dryRun     bool
		asJSON     bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a bot via managed MTProto (bots.createBot)",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Deny caller-asserted capability as proof of manager rights (Must 2).
			if cmd.Flags().Changed("can-manage-bots") || capability != "" {
				return writeResult(s, asJSON, envelope.StatusRefused,
					managedbots.CodeManagerCapabilitySelfAssert,
					"--can-manage-bots is not proof of manager rights (Deny self-assertion)", false)
			}
			mgr, err := managedbots.ResolveManager(testManagerRights)
			if err != nil {
				code := managedbots.CodeOf(err)
				if code == "" {
					code = managedbots.CodeManagerCannotManageBots
				}
				return writeResult(s, asJSON, envelope.StatusRefused, code, err.Error(), false)
			}
			req := managedbots.Request{
				Name:     name,
				Username: username,
				Manager:  mgr,
			}
			if dryRun {
				return runManagedDryRun(s, asJSON, req)
			}
			return runManagedLive(s, asJSON, req)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "bot display name")
	cmd.Flags().StringVar(&username, "username", "", "bot username")
	// Flag retained only as a refuse trap — never binds capability SSOT.
	cmd.Flags().StringVar(&capability, "can-manage-bots", "", "denied: caller self-assertion (use manager rights probe)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no MTProto)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	return cmd
}

func runManagedDryRun(s Streams, asJSON bool, req managedbots.Request) error {
	plan, err := managedbots.DryRunPlan(req)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, managedbots.CodeOf(err), err.Error(), false)
	}
	Warn(s, "dry-run: managed create local validation only (no MTProto mutate)")
	return writeResult(s, asJSON, envelope.StatusSuccess, managedbots.CodeDryRunPlan, plan, false)
}

func runManagedLive(s Streams, asJSON bool, req managedbots.Request) error {
	if err := managedbots.Prepare(req); err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, managedbots.CodeOf(err), err.Error(), false)
	}
	managedbots.NoteCreateAttempt()
	return writeResult(s, asJSON, envelope.StatusRefused, managedbots.CodeNotImplemented,
		"managed bots MTProto create not implemented in this slice", false)
}
