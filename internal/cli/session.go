package cli

import (
	"fmt"

	"github.com/spf13/cobra"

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
	return &cobra.Command{
		Use:   "login",
		Short: "Establish a durable user MTProto session (requires API credentials)",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, code := requireSessionCreds(s)
			if code != 0 {
				return errExit{code}
			}
			// Full gotd login lands in a later feature; baseline proves cred bind only.
			writeCode := writeEnvelope(s, envelope.StatusRefused, "session_login_not_implemented",
				"session login is not implemented in project-baseline (creds OK)", false)
			return errExit{writeCode}
		},
	}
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
	env, nerr := envelope.New(envelope.StatusRefused, "invalid_args", err.Error(), false, nil)
	if nerr != nil {
		return envelope.ExitFailed
	}
	_ = env.WriteJSON(s.Out)
	return env.ExitCode()
}
