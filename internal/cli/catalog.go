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
	)
	cmd := &cobra.Command{
		Use:   "run [file]",
		Short: "Run a mint catalog (stub in baseline)",
		// Must Exact surface: `tgctl catalog run --dry-run` (no file) must reach RunE.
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
			if dryRun {
				_ = sinkTemplate
				return writeErr(s, envelope.StatusSuccess, "dry_run_plan",
					"dry-run: catalog local validation OK (baseline stub)", false)
			}
			if _, code := requireSessionCreds(s); code != 0 {
				return errExit{code}
			}
			return writeErr(s, envelope.StatusRefused, "catalog_run_not_implemented",
				"catalog run is not implemented in project-baseline (creds OK)", false)
		},
	}
	cmd.Flags().StringVar(&sinkTemplate, "sink-template", "", "sink template applied to all rows")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "local validation + plan only (no MTProto)")
	return cmd
}
