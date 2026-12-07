package cli

import (
	"os"

	"tgctl/internal/broadcast"
	"tgctl/internal/envelope"

	"github.com/spf13/cobra"
)

func newBroadcastCmd(s Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "broadcast",
		Short: "Send / broadcast via Bot API using catalog bot tokens",
		Long:  "Explicit Bot API send path — Distinct from catalog run / BotFather mint. Tokens resolve from Closed mint catalog execution (Deny unbound --token).",
	}
	cmd.AddCommand(newBroadcastSendCmd(s))
	return cmd
}

func newBroadcastSendCmd(s Streams) *cobra.Command {
	var (
		catalogExec string
		bot         string
		token       string
		dests       []string
		text        string
		dryRun      bool
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:   "send",
		Short: "Send text to one or more destinations via Bot API",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return writeResult(s, asJSON, envelope.StatusFailed, "cwd_unavailable", err.Error(), false)
			}
			req := broadcast.Request{
				CatalogExecutionID: catalogExec,
				Bot:                bot,
				Token:              token,
				Dests:              dests,
				Text:               text,
				Cwd:                cwd,
			}
			if dryRun {
				return runBroadcastDryRun(s, asJSON, req)
			}
			return runBroadcastLive(s, asJSON, req)
		},
	}
	cmd.Flags().StringVar(&catalogExec, "catalog-execution-id", "", "Closed mint catalog_execution_id (required token bind)")
	cmd.Flags().StringVar(&bot, "bot", "", "catalog bot username to bind token from")
	cmd.Flags().StringVar(&token, "token", "", "optional; when set Must Exact-match catalog-bound token")
	cmd.Flags().StringArrayVar(&dests, "dest", nil, "destination chat id or @username (repeatable)")
	cmd.Flags().StringVar(&text, "text", "", "message text")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no Bot API)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	return cmd
}

func runBroadcastDryRun(s Streams, asJSON bool, req broadcast.Request) error {
	plan, err := broadcast.DryRunPlan(req)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, broadcast.CodeOf(err), err.Error(), false)
	}
	Warn(s, "dry-run: broadcast local validation only (no Bot API mutate)")
	return writeResult(s, asJSON, envelope.StatusSuccess, broadcast.CodeDryRunPlan, plan, false)
}

func runBroadcastLive(s Streams, asJSON bool, req broadcast.Request) error {
	if err := broadcast.Prepare(&req); err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, broadcast.CodeOf(err), err.Error(), false)
	}
	// Slice 1: Explicit live gate — validate then refuse (Deny fake success).
	broadcast.NoteLiveSendAttempt()
	return writeResult(s, asJSON, envelope.StatusRefused, broadcast.CodeNotImplemented,
		"broadcast live Bot API send not implemented in this slice", false)
}
