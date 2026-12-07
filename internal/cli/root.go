// Package cli owns the Cobra command tree for tgctl (SSOT — Deny flag/os.Args-only).
package cli

import (
	"io"
	"os"

	"github.com/spf13/cobra"

	"tgctl/internal/buildinfo"
)

// Streams is stdout/stderr for envelope writes (testable).
type Streams struct {
	Out io.Writer
	Err io.Writer
}

func defaultStreams() Streams {
	return Streams{Out: os.Stdout, Err: os.Stderr}
}

// NewRoot builds the root `tgctl` Cobra command with stub children.
func NewRoot(streams ...Streams) *cobra.Command {
	s := defaultStreams()
	if len(streams) > 0 {
		s = streams[0]
	}

	root := &cobra.Command{
		Use:   "tgctl",
		Short: "Telegram bot operations CLI",
		// Long carries Exact Version+Commit so root --help shares identity
		// with `tgctl version` / --version / -V (cli-semver-embed Must 3).
		Long:          "tgctl " + buildinfo.Display(),
		Version:       buildinfo.Display(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// Shared Exact identity: --version / -V / help ≡ buildinfo.
	// Register --version/-V BEFORE Cobra's InitDefaultVersionFlag would add
	// -v (pflag shorthand lookup is fixed at add time — Deny mutate-after).
	root.SetVersionTemplate("{{printf \"%s\\n\" .Version}}")
	if root.Flags().Lookup("version") == nil {
		root.Flags().BoolP("version", "V", false, "version for "+root.Name())
	}

	root.AddCommand(newVersionCmd(s))
	root.AddCommand(newSessionCmd(s))
	root.AddCommand(newBotCmd(s))
	root.AddCommand(newCatalogCmd(s))
	root.AddCommand(newBroadcastCmd(s))
	root.AddCommand(newManagedCmd(s))
	return root
}

