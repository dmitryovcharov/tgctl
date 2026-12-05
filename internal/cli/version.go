package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"tgctl/internal/buildinfo"
)

func newVersionCmd(s Streams) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print tgctl SemVer + commit (no Telegram credentials required)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON {
				payload := map[string]string{
					"version": buildinfo.SemVer(),
					"commit":  buildinfo.Rev(),
				}
				enc := json.NewEncoder(s.Out)
				enc.SetEscapeHTML(false)
				if err := enc.Encode(payload); err != nil {
					return err
				}
				return nil
			}
			_, err := fmt.Fprintln(s.Out, buildinfo.Line())
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print {version,commit} JSON on stdout")
	return cmd
}
