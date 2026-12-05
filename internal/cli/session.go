package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"tgctl/internal/config"
	"tgctl/internal/envelope"
)

func newSessionCmd(s Streams) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session",
		Short: "Telegram user session management",
	}
	cmd.AddCommand(newSessionLoginCmd(s))
	return cmd
}

func newSessionLoginCmd(s Streams) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Establish a durable user MTProto session (requires API credentials)",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, code := requireSessionCreds(s, asJSON)
			if code != 0 {
				return errExit{code}
			}
			return writeResult(s, asJSON, envelope.StatusRefused, "session_login_not_implemented",
				"session login is not implemented yet (creds OK)", false)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	return cmd
}

// errExit lets Cobra stop without printing usage while ExecuteExit maps the code.
type errExit struct{ code int }

func (e errExit) Error() string { return fmt.Sprintf("exit %d", e.code) }

// ExecuteExit is used by main: run cobra and translate errExit to codes without double envelopes.
func ExecuteExit(args []string, streams ...Streams) int {
	s := defaultStreams()
	if len(streams) > 0 {
		s = streams[0]
	}
	root := NewRoot(s)
	root.SetArgs(args)
	root.SetOut(s.Out)
	root.SetErr(s.Err)
	err := root.Execute()
	if err == nil {
		return 0
	}
	if ee, ok := err.(errExit); ok {
		return ee.code
	}
	// Unknown subcommand / cobra parse → refused exit 2 (envelope JSON for automations).
	return emitResult(s, true, envelope.StatusRefused, "invalid_args", err.Error(), false, nil)
}

func refuseMissingCreds(s Streams, asJSON bool, reason string) int {
	msg := "required Telegram API credentials are not set"
	switch reason {
	case config.RefuseMissingAPIID:
		msg = "TELEGRAM_API_ID is required for this command"
	case config.RefuseMissingAPIHash:
		msg = "TELEGRAM_API_HASH is required for this command"
	}
	return emitResult(s, asJSON, envelope.StatusRefused, reason, msg, false, nil)
}

func requireSessionCreds(s Streams, asJSON bool) (config.Creds, int) {
	creds, reason := config.BindSessionCreds()
	if reason != "" {
		return config.Creds{}, refuseMissingCreds(s, asJSON, reason)
	}
	return creds, 0
}
