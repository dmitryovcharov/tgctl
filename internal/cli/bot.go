package cli

import (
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
		name     string
		username string
		sink     string
		dryRun   bool
	)
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a bot via BotFather dialogue (stub in baseline)",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Must Exact surface: `tgctl bot create --dry-run` works without
			// credentials / session / lock — and without mint flags (baseline stub).
			if dryRun {
				return writeErr(s, envelope.StatusSuccess, "dry_run_plan",
					"dry-run: local validation OK (baseline stub)", false)
			}
			if name == "" || username == "" || sink == "" {
				return writeErr(s, envelope.StatusRefused, "invalid_args",
					"required flags: --name, --username, --sink", false)
			}
			if _, code := requireSessionCreds(s); code != 0 {
				return errExit{code}
			}
			return writeErr(s, envelope.StatusRefused, "bot_create_not_implemented",
				"bot create is not implemented in project-baseline (creds OK)", false)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "bot display name")
	cmd.Flags().StringVar(&username, "username", "", "bot username")
	cmd.Flags().StringVar(&sink, "sink", "", "secret sink (file:…|stdout-json)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no MTProto)")
	return cmd
}

func writeErr(s Streams, status envelope.Status, code, message string, retryable bool) error {
	exit := writeEnvelope(s, status, code, message, retryable)
	if exit == 0 {
		return nil
	}
	return errExit{exit}
}
