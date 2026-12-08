package cli

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"tgctl/internal/bfparser"
	"tgctl/internal/config"
	"tgctl/internal/dialogue"
	"tgctl/internal/envelope"
	"tgctl/internal/newbot"
	"tgctl/internal/secretsink"
	"tgctl/internal/usersession"
)

const (
	// EnvLiveBotFather is the Explicit opt-in for real gotd BotFather traffic.
	// Default CI Must not set this — Deny requiring live Telegram in tests.
	EnvLiveBotFather = "TGCTL_LIVE_BOTFATHER"
	// CodeLiveBotFatherRequired is refused when gotd would run without opt-in.
	CodeLiveBotFatherRequired = "live_botfather_required"
)

// testLiveExchange, when non-nil, replaces gotd BotFather transport (tests only).
var testLiveExchange newbot.Exchange

// SetTestLiveExchange injects a non-gotd Exchange for tests (nil clears).
func SetTestLiveExchange(x newbot.Exchange) {
	testLiveExchange = x
}

// liveBotFatherOptIn reports Explicit env gate for real MTProto BotFather.
func liveBotFatherOptIn() bool {
	v := strings.TrimSpace(os.Getenv(EnvLiveBotFather))
	switch strings.ToLower(v) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// runLiveBotCreate opens the durable journal and drives dialogue → Closed sink → completed.
// Caller Must already EnsureDurableCreate for new ops and set dec.OperationID.
func runLiveBotCreate(
	ctx context.Context,
	s Streams,
	asJSON bool,
	prep newbot.Prepared,
	opsRoot string,
	dec newbot.Decision,
	creds config.Creds,
) error {
	opID := dec.OperationID
	if opID == "" {
		return writeResult(s, asJSON, envelope.StatusRefused, newbot.CodeOperationIDInvalid, "operation_id required", false)
	}

	jp, ip := newbot.JournalPaths(opsRoot, opID)
	sess, err := newbot.OpenSession(jp, ip, prep)
	if err != nil {
		return writeResult(s, asJSON, envelope.StatusRefused, dialogueCode(err), err.Error(), false)
	}

	sink, err := openDialogueSink(s, prep.CanonicalSink)
	if err != nil {
		code := secretsink.CodeOf(err)
		if code == "" {
			code = "unknown_sink"
		}
		return writeResult(s, asJSON, envelope.StatusRefused, code, err.Error(), false)
	}

	// Delivery-only: pending_result → Closed sink. Deny requiring Telegram
	// session/gotd for sink recovery (Must survive creds/session absence).
	if sess.Journal.Tip().State == dialogue.StatePendingResult {
		if err := sess.DeliverPending(sink, ""); err != nil {
			return writeResult(s, asJSON, envelope.StatusRefused, dialogueCode(err), err.Error(), false)
		}
		return emitBotCreated(s, asJSON, prep, opID)
	}

	drive := func(ctx context.Context, x newbot.Exchange) error {
		return sess.Drive(ctx, x, bfparser.LocaleEN, sink)
	}

	if testLiveExchange != nil {
		// CI / harness inject — no live Telegram, no TGCTL_LIVE_BOTFATHER required.
		if err := drive(ctx, testLiveExchange); err != nil {
			return writeDriveRefuse(s, asJSON, err)
		}
		return emitBotCreated(s, asJSON, prep, opID)
	}

	if !liveBotFatherOptIn() {
		return writeResult(s, asJSON, envelope.StatusRefused, CodeLiveBotFatherRequired,
			"live BotFather Requires Explicit "+EnvLiveBotFather+"=1 (default CI Denies live Telegram)", false)
	}

	if err := withGotdExchange(ctx, creds, drive); err != nil {
		return writeDriveRefuse(s, asJSON, err)
	}
	return emitBotCreated(s, asJSON, prep, opID)
}

func emitBotCreated(s Streams, asJSON bool, prep newbot.Prepared, opID string) error {
	kind, _, _ := secretsink.Parse(prep.CanonicalSink)
	if kind == secretsink.KindStdoutJSON {
		return nil
	}
	data, err := json.Marshal(map[string]string{
		"operation_id": opID,
		"username":     prep.NormalizedUsername,
	})
	if err != nil {
		return writeResult(s, true, envelope.StatusFailed, "envelope_invariant", "marshal create data", false)
	}
	exit := emitResult(s, asJSON, envelope.StatusSuccess, "bot_created", "bot create delivered to file sink", false, data)
	if exit == 0 {
		return nil
	}
	return errExit{exit}
}

func openDialogueSink(s Streams, canonical string) (dialogue.Sink, error) {
	kind, path, err := secretsink.Parse(canonical)
	if err != nil {
		return nil, err
	}
	switch kind {
	case secretsink.KindStdoutJSON:
		return &secretsink.StdoutJSONSink{Out: s.Out, Err: s.Err}, nil
	case secretsink.KindFile:
		return &secretsink.FileSink{Path: path}, nil
	default:
		return nil, err
	}
}

func writeDriveRefuse(s Streams, asJSON bool, err error) error {
	code := dialogueCode(err)
	if code == "" {
		code = "bot_create_failed"
	}
	return writeResult(s, asJSON, envelope.StatusRefused, code, err.Error(), false)
}

func dialogueCode(err error) string {
	if err == nil {
		return ""
	}
	if c := cancelRefuseCode(err); c != "" {
		return c
	}
	if c := newbot.CodeOf(err); c != "" {
		return c
	}
	if c := dialogue.CodeOf(err); c != "" {
		return c
	}
	if c := usersession.CodeOf(err); c != "" {
		return c
	}
	msg := err.Error()
	if i := strings.IndexByte(msg, ':'); i > 0 {
		return msg[:i]
	}
	return ""
}
