package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Version is overridden by later SemVer embed feature; baseline prints stub.
var Version = "dev"

func newVersionCmd(s Streams) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print tgctl version (no Telegram credentials required)",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _ = fmt.Fprintf(s.Out, "tgctl %s\n", Version)
			return nil
		},
	}
}
