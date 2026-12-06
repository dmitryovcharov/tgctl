package cli

import (
	"os"

	"tgctl/internal/config"
	"tgctl/internal/dialogue"
	"tgctl/internal/envelope"
	"tgctl/internal/newbot"

	"github.com/spf13/cobra"
)

// configCredsNone is an empty Creds for delivery-only pending_result (no Telegram).
func configCredsNone() config.Creds { return config.Creds{} }

// journalTipIsPendingResult reports durable tip == pending_result for opID.
func journalTipIsPendingResult(opsRoot, opID string) (bool, error) {
	jp, _ := newbot.JournalPaths(opsRoot, opID)
	j, err := dialogue.OpenJournal(jp)
	if err != nil {
		return false, err
	}
	return j.Tip().State == dialogue.StatePendingResult, nil
}

func newBotCmd(s Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bot",
		Short: "Bot mint operations",
	}
	cmd.AddCommand(newBotCreateCmd(s))
	return cmd
}

func openOpsStore() (*newbot.DirStore, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	root, err := newbot.OpsRootAbs(cwd, "")
	if err != nil {
		return nil, "", err
	}
	return newbot.OpenDirStore(root), root, nil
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
				return runDryRunBotCreate(s, asJSON, name, username, sink, operationID)
			}
			if name == "" || username == "" || sink == "" {
				return writeResult(s, asJSON, envelope.StatusRefused, "invalid_args",
					"required flags: --name, --username, --sink", false)
			}
			prep, err := newbot.Prepare(newbot.Request{
				Name: name, Username: username, Sink: sink, OperationID: operationID,
			})
			if err != nil {
				return writeResult(s, asJSON, envelope.StatusRefused, newbot.CodeOf(err), err.Error(), false)
			}
			store, opsRoot, err := openOpsStore()
			if err != nil {
				return writeResult(s, asJSON, envelope.StatusFailed, "ops_root_unavailable", err.Error(), false)
			}
			dec, err := newbot.Resolve(store, prep)
			if err != nil {
				return writeResult(s, asJSON, envelope.StatusRefused, newbot.CodeOf(err), err.Error(), false)
			}
			// Durable create before creds so operation_id resume/reuse SSOT survives
			// missing_creds refuses across process restarts.
			if dec.Action == newbot.ActionCreate {
				opID, err := newbot.EnsureDurableCreate(opsRoot, prep, dec)
				if err != nil {
					code := newbot.CodeOf(err)
					if code == "" {
						code = "journal_unfinished"
					}
					return writeResult(s, asJSON, envelope.StatusRefused, code, err.Error(), false)
				}
				dec.OperationID = opID
				dec.Action = newbot.ActionResume
			}
			// pending_result delivery-only: skip Telegram creds/session (sink only).
			if pending, err := journalTipIsPendingResult(opsRoot, dec.OperationID); err != nil {
				return writeResult(s, asJSON, envelope.StatusRefused, dialogueCode(err), err.Error(), false)
			} else if pending {
				return runLiveBotCreate(cmd.Context(), s, asJSON, prep, opsRoot, dec, configCredsNone())
			}
			creds, code := requireSessionCreds(s, asJSON)
			if code != 0 {
				return errExit{code}
			}
			return runLiveBotCreate(cmd.Context(), s, asJSON, prep, opsRoot, dec, creds)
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

// runDryRunBotCreate always performs local validation (Must 4) then prints a
// deterministic plan. Bare (no mint flags) is Closed Exact allow after
// ValidateBareDryRun; mint flags go through Prepare+Resolve (read-only store).
func runDryRunBotCreate(s Streams, asJSON bool, name, username, sink, operationID string) error {
	store, _, err := openOpsStore()
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusFailed, "ops_root_unavailable", err.Error(), false)
	}
	plan, err := newbot.DryRunPlan(store, newbot.Request{
		Name: name, Username: username, Sink: sink, OperationID: operationID,
	})
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, newbot.CodeOf(err), err.Error(), false)
	}
	Warn(s, "dry-run: no MTProto, no sink publish, no durable state")
	return writeResult(s, asJSON, envelope.StatusSuccess, "dry_run_plan", plan, false)
}
