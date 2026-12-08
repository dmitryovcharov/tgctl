package cli

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"tgctl/internal/config"
	"tgctl/internal/envelope"
	"tgctl/internal/usersession"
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
	var (
		asJSON      bool
		dryRun      bool
		forceUnlock bool
	)
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Establish a durable user MTProto session (requires API credentials)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return writeResult(s, asJSON, envelope.StatusFailed, "cwd_unavailable", "cannot resolve process CWD", false)
			}
			dotenv, err := config.ExactDotEnvPath(cwd)
			if err != nil {
				return writeResult(s, asJSON, envelope.StatusFailed, "cwd_unavailable", "cannot resolve Exact .env path", false)
			}
			if err := config.LoadExactDotEnv(dotenv, cwd); err != nil {
				code := "dotenv_load_failed"
				if err == config.ErrDotEnvPathNotExact || containsStr(err.Error(), "dotenv_path_not_exact") {
					code = "dotenv_path_not_exact"
				}
				return writeResult(s, asJSON, envelope.StatusRefused, code, "Exact .env load refused", false)
			}

			creds, reason := config.BindSessionCreds()
			if reason != "" {
				return errExit{refuseMissingCreds(s, asJSON, reason)}
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Minute)
			defer cancel()

			res := usersession.Login(ctx, usersession.Options{
				Creds:       creds,
				DryRun:      dryRun,
				ForceUnlock: forceUnlock,
				Journal:     s.Err,
				Interactive: usersession.StdinIsTTY(),
				Prompt:      ttyPrompt{errOut: s.Err},
			})
			st := envelope.StatusRefused
			switch res.Status {
			case "success":
				st = envelope.StatusSuccess
			case "failed":
				st = envelope.StatusFailed
			}
			return writeResult(s, asJSON, st, res.Code, res.Message, false)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "emit CLI envelope JSON on stdout")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "validate creds/path policy without creating or modifying the session file")
	cmd.Flags().BoolVar(&forceUnlock, "force-unlock", false, "journal Explicit unlock intent (cannot steal a live flock; OS releases on process exit)")
	return cmd
}

func containsStr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}

// errExit lets Cobra stop without printing usage while ExecuteExit maps the code.
type errExit struct{ code int }

func (e errExit) Error() string { return fmt.Sprintf("exit %d", e.code) }

// ExecuteExit is used by main: run cobra and translate errExit to codes without double envelopes.
// Root command context is canceled on supported graceful signals (SIGINT/SIGTERM on unix;
// os.Interrupt on Windows) — abrupt SIGKILL/TerminateProcess is recovery-only (no handler).
func ExecuteExit(args []string, streams ...Streams) int {
	s := defaultStreams()
	if len(streams) > 0 {
		s = streams[0]
	}
	ctx, stop := NotifyGracefulAll(context.Background())
	defer stop()
	root := NewRoot(s)
	root.SetArgs(args)
	root.SetOut(s.Out)
	root.SetErr(s.Err)
	return mapRootExecuteError(s, root.ExecuteContext(ctx))
}

// mapRootExecuteError translates cobra ExecuteContext errors for ExecuteExit.
// Graceful cancel/deadline Must map to Exact operation_canceled — Deny
// collapsing them into invalid_args (Must 9 / exit-codes SSOT).
func mapRootExecuteError(s Streams, err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(errExit); ok {
		return ee.code
	}
	if code := cancelRefuseCode(err); code != "" {
		return emitResult(s, true, envelope.StatusRefused, code, err.Error(), false, nil)
	}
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
