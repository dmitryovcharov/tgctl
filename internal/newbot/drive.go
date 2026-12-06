package newbot

import (
	"context"

	"tgctl/internal/bfparser"
	"tgctl/internal/dialogue"
)

// Drive runs Closed dialogue steps via Exchange until pending_result delivery
// completes, or a terminal refuse (failed / dialogue_unknown).
func (s *Session) Drive(ctx context.Context, x Exchange, locale bfparser.Locale, sink dialogue.Sink) error {
	if s == nil || s.Journal == nil {
		return refuse(CodeInvalidArgs, "session required")
	}
	if x == nil {
		return refuse(CodeInvalidArgs, "exchange required")
	}
	if sink == nil {
		return refuse(CodeInvalidArgs, "sink required")
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		tip := s.Journal.Tip()
		switch tip.State {
		case dialogue.StateIdle:
			if err := s.BeginNewBot(); err != nil {
				return err
			}
			continue
		case dialogue.StateSendPending:
			if tip.SendIntent == nil || tip.SendIntent.RandomID == 0 {
				return refuse(dialogue.CodeRandomIDReuse, "send_pending Requires durable SendIntent.random_id")
			}
			msg := messageNewBot
			if tip.SendIntent.Message != "" {
				msg = tip.SendIntent.Message
			}
			if !tip.SendIntent.RPCStarted {
				if err := s.Journal.ResumeSend(*tip.SendIntent, true); err != nil {
					return err
				}
			}
			// Exact durable random_id — Deny remint on unresolved send resume.
			reply, err := x.RoundTrip(ctx, msg, tip.SendIntent.RandomID)
			if err != nil {
				_ = s.Journal.MarkUnproven()
				return err
			}
			if err := s.OnReply(locale, reply); err != nil {
				return err
			}
		case dialogue.StateAwaitName:
			intent, err := s.ensureAwaitOutbound(stepName, s.Prep.NameExact)
			if err != nil {
				return err
			}
			reply, err := x.RoundTrip(ctx, intent.Message, intent.RandomID)
			if err != nil {
				_ = s.Journal.MarkUnproven()
				return err
			}
			if err := s.OnReply(locale, reply); err != nil {
				return err
			}
		case dialogue.StateAwaitUsername:
			user := s.Prep.RawArgs["username"]
			if user == "" {
				user = s.Prep.NormalizedUsername
			}
			intent, err := s.ensureAwaitOutbound(stepUsername, user)
			if err != nil {
				return err
			}
			reply, err := x.RoundTrip(ctx, intent.Message, intent.RandomID)
			if err != nil {
				_ = s.Journal.MarkUnproven()
				return err
			}
			if err := s.OnReply(locale, reply); err != nil {
				return err
			}
		case dialogue.StatePendingResult:
			return s.DeliverPending(sink, "")
		case dialogue.StateCompleted:
			return nil
		case dialogue.StateFailed:
			code := s.LastCode
			if code == "" {
				code = "bot_create_failed"
			}
			return refuse(code, "BotFather dialogue tip is failed (proven no mint)")
		case dialogue.StateDialogueUnknown:
			code := s.LastCode
			if code == "" {
				code = CodeBotfatherUnexpected
			}
			return refuse(code, "dialogue_unknown; manual resolve required")
		default:
			return refuse(dialogue.CodeTransitionInvalid, "unexpected journal state "+string(tip.State))
		}
	}
}

// ensureAwaitOutbound binds Exact durable SendIntent on await_* tip (reuse on
// resume) and one-shot marks RPCStarted before RoundTrip — Deny remint.
func (s *Session) ensureAwaitOutbound(step, message string) (dialogue.SendIntent, error) {
	tip := s.Journal.Tip()
	intent := dialogue.SendIntent{
		Peer:        s.Peer,
		Message:     message,
		OperationID: tip.OperationID,
		Step:        step,
	}
	if tip.SendIntent != nil &&
		tip.SendIntent.Step == step &&
		tip.SendIntent.Message == message &&
		tip.SendIntent.Peer == s.Peer &&
		tip.SendIntent.OperationID == tip.OperationID &&
		tip.SendIntent.RandomID != 0 {
		intent.RandomID = tip.SendIntent.RandomID
		intent.RPCStarted = tip.SendIntent.RPCStarted
	} else {
		intent.RandomID = s.nextRandom()
	}
	if err := s.Journal.BindOutbound(intent, s.IDs); err != nil {
		return dialogue.SendIntent{}, err
	}
	bound := *s.Journal.Tip().SendIntent
	if !bound.RPCStarted {
		if err := s.Journal.ResumeSend(bound, true); err != nil {
			return dialogue.SendIntent{}, err
		}
		bound = *s.Journal.Tip().SendIntent
	}
	return bound, nil
}
