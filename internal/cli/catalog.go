package cli

import (
	"github.com/spf13/cobra"

	"tgctl/internal/catalog"
	"tgctl/internal/envelope"
)

func newCatalogCmd(s Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "catalog",
		Short: "Declarative bot mint catalog",
	}
	cmd.AddCommand(newCatalogRunCmd(s))
	return cmd
}

func newCatalogRunCmd(s Streams) *cobra.Command {
	var (
		sinkTemplate string
		dryRun       bool
		asJSON       bool
		newExecution bool
	)
	cmd := &cobra.Command{
		Use:   "run [file]",
		Short: "Run a mint catalog",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun {
				return runCatalogDryRun(s, asJSON, args, sinkTemplate)
			}
			creds, code := requireSessionCreds(s, asJSON)
			if code != 0 {
				return errExit{code}
			}
			return runCatalogLive(cmd.Context(), s, asJSON, args[0], sinkTemplate, newExecution, creds)
		},
	}
	cmd.Flags().StringVar(&sinkTemplate, "sink-template", "", "sink template applied to all rows (Exact {u}|{n})")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no MTProto)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	cmd.Flags().BoolVar(&newExecution, "new-execution", false, "force a new catalog execution id")
	return cmd
}

func runCatalogDryRun(s Streams, asJSON bool, args []string, sinkTemplate string) error {
	// Must 4: dry-run = full preflight + deterministic plan. Catalog file is
	// required (Deny success stub when preflight never ran). Still no creds/session.
	if len(args) != 1 {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeInvalidArgs,
			"catalog file required for dry-run preflight", false)
	}
	cf, err := catalog.LoadJSON(args[0])
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}
	plan, err := catalog.DryRunPlan(cf, sinkTemplate)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, catalog.CodeOf(err), err.Error(), false)
	}
	Warn(s, "dry-run: catalog full preflight only (no session lock / no durable mutate)")
	return writeResult(s, asJSON, envelope.StatusSuccess, catalog.CodeDryRunPlan, plan, false)
}
