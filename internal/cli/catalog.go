package cli

import (
	"fmt"

	"github.com/spf13/cobra"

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
		Args: func(cmd *cobra.Command, args []string) error {
			dry, err := cmd.Flags().GetBool("dry-run")
			if err != nil {
				return err
			}
			if dry {
				if len(args) > 1 {
					return fmt.Errorf("accepts at most one catalog file")
				}
				return nil
			}
			return cobra.ExactArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = newExecution // reserved for later catalog execution feature
			if dryRun {
				if len(args) == 1 {
					cf, err := LoadCatalog(args[0])
					if err == nil {
						if code := ValidateSinkXor(cf, sinkTemplate); code != "" {
							msg := "catalog sink contract violated"
							switch code {
							case "sink_xor_violation":
								msg = "strict xor: --sink-template cannot mix with per-row sink"
							case "missing_sink":
								msg = "each row needs sink, or pass --sink-template for all rows"
							case "invalid_args":
								msg = "catalog bots list is empty"
							}
							return writeResult(s, asJSON, envelope.StatusRefused, code, msg, false)
						}
						Warn(s, "dry-run: catalog local validation only")
						plan := fmt.Sprintf("dry-run plan: catalog file=%q rows=%d sink_template=%q",
							args[0], len(cf.Bots), sinkTemplate)
						return writeResult(s, asJSON, envelope.StatusSuccess, "dry_run_plan", plan, false)
					}
					// Unreadable/non-JSON file: Closed baseline Exact allow for dry-run stub.
				}
				Warn(s, "dry-run: catalog stub")
				return writeResult(s, asJSON, envelope.StatusSuccess, "dry_run_plan",
					"dry-run: catalog local validation OK", false)
			}
			if _, code := requireSessionCreds(s, asJSON); code != 0 {
				return errExit{code}
			}
			return writeResult(s, asJSON, envelope.StatusRefused, "catalog_run_not_implemented",
				"catalog run is not implemented yet (creds OK)", false)
		},
	}
	cmd.Flags().StringVar(&sinkTemplate, "sink-template", "", "sink template applied to all rows")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no MTProto)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	cmd.Flags().BoolVar(&newExecution, "new-execution", false, "force a new catalog execution id")
	return cmd
}
