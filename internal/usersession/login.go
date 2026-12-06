package usersession

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
	"golang.org/x/net/proxy"

	"tgctl/internal/config"
)

// Prompt collects interactive login secrets. Implementations Must not log values.
type Prompt interface {
	Phone(ctx context.Context) (string, error)
	Code(ctx context.Context, sent *tg.AuthSentCode) (string, error)
	Password(ctx context.Context) (string, error)
}

// Result is the outcome of Login / DryRun checks (no secrets).
type Result struct {
	Status  string // success | refused | failed
	Code    string
	Message string
}

// Options configures session login.
type Options struct {
	Creds       config.Creds
	DryRun      bool
	Interactive bool // false → refuse when interactive input would be required
	Prompt      Prompt
	// ForceUnlock journals Explicit --force-unlock intent (Cannot steal live flock).
	ForceUnlock bool
	// Journal is where force-unlock lines go (default stderr).
	Journal io.Writer
	// RunAuth, when non-nil, replaces the live gotd auth dial (tests inject).
	RunAuth func(ctx context.Context, apiID int, apiHash string, storage session.Storage, p Prompt) error
}

// requireAPICreds refuses missing/empty API id or hash before any session reuse
// or dial. Whitespace-only → empty (Deny silent normalize to present).
func requireAPICreds(c config.Creds) (apiID int, refuse string) {
	id := strings.TrimSpace(c.APIID)
	hash := strings.TrimSpace(c.APIHash)
	switch {
	case id == "" && hash == "":
		return 0, config.RefuseMissingCreds
	case id == "":
		return 0, config.RefuseMissingAPIID
	case hash == "":
		return 0, config.RefuseMissingAPIHash
	}
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return 0, config.RefuseMissingAPIID
	}
	return n, ""
}

// Login performs dry-run / reuse / interactive login under path safety rules.
func Login(ctx context.Context, opt Options) Result {
	apiID, refuse := requireAPICreds(opt.Creds)
	if refuse != "" {
		return Result{Status: "refused", Code: refuse, Message: "required Telegram API credentials are not set"}
	}

	r, err := Resolve(opt.Creds.SessionPath)
	if err != nil {
		return refusePath(err)
	}

	if opt.DryRun {
		// Must not require or hold the session lock (no MTProto).
		class, err := Inspect(ctx, r)
		if err != nil {
			return refusePath(err)
		}
		return Result{
			Status:  "success",
			Code:    CodeDryRunPlan,
			Message: fmt.Sprintf("dry-run: would use session path %s (class=%d); no session create/modify", r.AbsFile, class),
		}
	}

	if opt.ForceUnlock {
		WriteForceUnlockJournal(opt.Journal, r.AbsFile)
	}

	class, err := Prepare(ctx, r)
	if err != nil {
		return refusePath(err)
	}

	// Single-writer lock before reuse or MTProto (Deny concurrent dialogue share).
	lock, err := AcquireSessionLock(r)
	if err != nil {
		if CodeOf(err) == RefuseBusy {
			return Result{Status: "refused", Code: RefuseBusy, Message: "session lock held by another process"}
		}
		return refusePath(err)
	}
	defer lock.Release()

	switch class {
	case SessionCorrupt:
		return Result{Status: "refused", Code: RefuseCorrupt, Message: "existing session is corrupt or ambiguous; Deny silent re-login overwrite"}
	case SessionValid:
		// Creds already required above — reuse never skips API id/hash refuse.
		return Result{Status: "success", Code: CodeSessionReused, Message: "existing valid session reused; no re-prompt"}
	}

	// Absent → interactive login required.
	if !opt.Interactive {
		return Result{Status: "refused", Code: RefuseNoTTY, Message: "session login requires an interactive TTY"}
	}
	if opt.Prompt == nil {
		return Result{Status: "refused", Code: RefuseNoTTY, Message: "session login requires interactive prompts"}
	}

	storage, err := OpenBoundStorage(r)
	if err != nil {
		return refusePath(err)
	}
	defer storage.Close()

	run := opt.RunAuth
	if run == nil {
		run = defaultRunAuth
	}
	if err := run(ctx, apiID, strings.TrimSpace(opt.Creds.APIHash), storage, opt.Prompt); err != nil {
		m := MapAuthError(err)
		return Result{Status: m.Status, Code: m.Code, Message: m.Msg}
	}
	if err := storage.EnsureMode0600At(); err != nil {
		return refusePath(err)
	}
	return Result{Status: "success", Code: CodeLoginOK, Message: "session login completed"}
}

func refusePath(err error) Result {
	code := CodeOf(err)
	if code == "" {
		code = RefuseUnsafePath
	}
	return Result{Status: "refused", Code: code, Message: err.Error()}
}

func defaultRunAuth(ctx context.Context, apiID int, apiHash string, storage session.Storage, p Prompt) error {
	// Dial via process env proxy (ALL_PROXY / HTTPS_PROXY / HTTP_PROXY) when set —
	// no hardcoded SOCKS host. Direct dial when unset (lab/CI without tunnel).
	client := telegram.NewClient(apiID, apiHash, telegram.Options{
		SessionStorage: storage,
		Resolver: dcs.Plain(dcs.PlainOptions{
			Dial: proxy.Dial,
		}),
	})
	return client.Run(ctx, func(ctx context.Context) error {
		flow := auth.NewFlow(promptAuth{Prompt: p}, auth.SendCodeOptions{})
		return flow.Run(ctx, client.Auth())
	})
}

type promptAuth struct {
	Prompt Prompt
}

func (p promptAuth) Phone(ctx context.Context) (string, error) {
	return p.Prompt.Phone(ctx)
}

func (p promptAuth) Password(ctx context.Context) (string, error) {
	return p.Prompt.Password(ctx)
}

func (p promptAuth) Code(ctx context.Context, sent *tg.AuthSentCode) (string, error) {
	return p.Prompt.Code(ctx, sent)
}

func (p promptAuth) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error {
	return nil
}

func (p promptAuth) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, fmt.Errorf("%s: sign-up not supported by tgctl session login", CodeAuthFailed)
}
