package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"tgctl/internal/envelope"
)

func newBotCmd(s Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bot",
		Short: "Bot mint operations",
	}
	cmd.AddCommand(newBotCreateCmd(s))
	return cmd
}

func newBotCreateCmd(s Streams) *cobra.Command {
	var (
		name        string
		username    string
		sink        string
		operationID string
		dryRun      bool
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a bot via BotFather dialogue",
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun {
				// Closed baseline Exact: `bot create --dry-run` (no mint flags) is allow.
				// When any mint flag is present → full local validation.
				anyFlag := name != "" || username != "" || sink != "" || operationID != ""
				if anyFlag {
					if name == "" || username == "" || sink == "" {
						return writeResult(s, asJSON, envelope.StatusRefused, "invalid_args",
							"dry-run with mint flags requires --name, --username, --sink", false)
					}
					if _, _, refuse := ParseSink(sink); refuse != "" {
						msg := "sink must be file:<path> or stdout-json"
						if refuse == "invalid_args" {
							msg = "empty or incomplete sink"
						}
						return writeResult(s, asJSON, envelope.StatusRefused, refuse, msg, false)
					}
				}
				Warn(s, "dry-run: no MTProto, no sink publish, no durable state")
				plan := fmt.Sprintf("dry-run plan: create name=%q username=%q sink=%q operation_id=%q",
					name, username, sink, operationID)
				return writeResult(s, asJSON, envelope.StatusSuccess, "dry_run_plan", plan, false)
			}
			if name == "" || username == "" || sink == "" {
				return writeResult(s, asJSON, envelope.StatusRefused, "invalid_args",
					"required flags: --name, --username, --sink", false)
			}
			if _, _, refuse := ParseSink(sink); refuse != "" {
				return writeResult(s, asJSON, envelope.StatusRefused, refuse,
					"sink must be file:<path> or stdout-json", false)
			}
			if _, code := requireSessionCreds(s, asJSON); code != 0 {
				return errExit{code}
			}
			return writeResult(s, asJSON, envelope.StatusRefused, "bot_create_not_implemented",
				"bot create dialogue is not implemented yet (creds OK)", false)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "bot display name")
	cmd.Flags().StringVar(&username, "username", "", "bot username")
	cmd.Flags().StringVar(&sink, "sink", "", "secret sink (file:…|stdout-json)")
	cmd.Flags().StringVar(&operationID, "operation-id", "", "resume/create Exact operation id")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no MTProto)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	return cmd
}
