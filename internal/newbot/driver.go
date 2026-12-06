package newbot

import (
	"path/filepath"
	"strings"

	"tgctl/internal/bfparser"
	"tgctl/internal/dialogue"
)

const (
	defaultPeer     = "botfather"
	stepNewBot      = "newbot"
	stepName        = "name"
	stepUsername    = "username"
	messageNewBot   = "/newbot"
)

// Session drives one /newbot dialogue through Closed journal + bfparser + sink.
// Network I/O is out of band — callers inject BotFather reply text (tests / later gotd wire).
type Session struct {
	Journal   *dialogue.Journal
	Prep      Prepared
	IDs       *dialogue.AccountRandomIDs
	Peer      string
	LastToken string
	LastCode  string // last terminal BotFather refuse code (Must 2)
	rnd       int64
}

// CreateSession writes durable idle for a new operation (live or local harness).
func CreateSession(journalPath string, prep Prepared, opID string, idsPath string) (*Session, error) {
	if strings.TrimSpace(opID) == "" {
		return nil, refuse(CodeOperationIDInvalid, "operation_id required to create session")
	}
	if err := ValidateOperationID(opID); err != nil {
		return nil, err
	}
	j, err := dialogue.Create(journalPath, dialogue.CreateOpts{
		OperationID: opID,
		RawArgs:     prep.RawArgs,
		ResumeKey:   prep.ResumeKey,
		Sink:        prep.CanonicalSink,
	})
	if err != nil {
		return nil, err
	}
	ids, err := dialogue.OpenAccountRandomIDs(idsPath)
	if err != nil {
		return nil, err
	}
	return &Session{Journal: j, Prep: prep, IDs: ids, Peer: defaultPeer, rnd: 1}, nil
}

// BeginNewBot persists the first /newbot send intent (idle→send_pending).
func (s *Session) BeginNewBot() error {
	if s == nil || s.Journal == nil {
		return refuse(CodeInvalidArgs, "session required")
	}
	if err := dialogue.RefuseAutoNewBot(s.Journal.Tip().State); err != nil {
		return err
	}
	intent := dialogue.SendIntent{
		Peer:        s.Peer,
		Message:     messageNewBot,
		RandomID:    s.nextRandom(),
		OperationID: s.Journal.Tip().OperationID,
		Step:        stepNewBot,
	}
	return s.Journal.BeginSend(intent, s.IDs)
}

// OnReply classifies injected BotFather text and advances Closed transitions.
// Does not send MTProto — only journal + parser (Must 2 local wire).
func (s *Session) OnReply(locale bfparser.Locale, text string) error {
	if s == nil || s.Journal == nil {
		return refuse(CodeInvalidArgs, "session required")
	}
	tip := s.Journal.Tip()
	switch tip.State {
	case dialogue.StateSendPending, dialogue.StateAwaitName, dialogue.StateAwaitUsername:
		// ok
	case dialogue.StatePendingResult:
		return refuse(CodeUnfinished, "pending_result allows delivery-only retry (Deny new BotFather classify)")
	default:
		return refuse(dialogue.CodeTransitionInvalid, "reply not expected in state "+string(tip.State))
	}

	res := bfparser.Parse(bfparser.Input{
		Locale:            locale,
		Text:              text,
		RequestedUsername: s.Prep.NormalizedUsername,
	})
	switch res.Class {
	case bfparser.ClassAskName:
		if tip.State != dialogue.StateSendPending {
			return refuse(CodeBotfatherUnexpected, "ask_name out of order")
		}
		return s.Journal.Advance(dialogue.StateAwaitName, nil)
	case bfparser.ClassAskUsername:
		if tip.State != dialogue.StateAwaitName && tip.State != dialogue.StateSendPending {
			return refuse(CodeBotfatherUnexpected, "ask_username out of order")
		}
		return s.Journal.Advance(dialogue.StateAwaitUsername, nil)
	case bfparser.ClassSuccess:
		if tip.State != dialogue.StateAwaitUsername && tip.State != dialogue.StateSendPending {
			return refuse(CodeBotfatherUnexpected, "success out of order")
		}
		if res.Token == "" {
			if err := s.Journal.MarkUnproven(); err != nil {
				return err
			}
			s.LastCode = CodeTokenParseFailed
			return refuse(s.LastCode, res.SafeSummary())
		}
		s.LastToken = res.Token
		opID := tip.OperationID
		user := s.Prep.NormalizedUsername
		tok := res.Token
		return s.Journal.Advance(dialogue.StatePendingResult, func(r *dialogue.Record) {
			r.Pending = &dialogue.PendingResult{
				OperationID: opID,
				Username:    user,
				Token:       tok,
			}
		})
	case bfparser.ClassUsernameOccupied, bfparser.ClassNameInvalid:
		if err := s.Journal.MarkFailedProven(); err != nil {
			return err
		}
		s.LastCode = CodeFromParser(res.Class)
		return refuse(s.LastCode, res.SafeSummary())
	case bfparser.ClassBotIdentityMismatch, bfparser.ClassTokenParseFailed, bfparser.ClassBotfatherUnexpected:
		if err := s.Journal.MarkUnproven(); err != nil {
			return err
		}
		s.LastCode = CodeFromParser(res.Class)
		return refuse(s.LastCode, res.SafeSummary())
	default:
		if err := s.Journal.MarkUnproven(); err != nil {
			return err
		}
		s.LastCode = CodeBotfatherUnexpected
		return refuse(s.LastCode, res.SafeSummary())
	}
}

// DeliverPending runs Closed sink delivery then completed (Must 3).
// Username+token identity comes from durable tip.Pending only (Deny Prep override).
// Optional token arg Must match durable tip when both set.
func (s *Session) DeliverPending(sink dialogue.Sink, token string) error {
	if s == nil || s.Journal == nil {
		return refuse(CodeInvalidArgs, "session required")
	}
	tip := s.Journal.Tip()
	pr := dialogue.PendingResult{OperationID: tip.OperationID}
	if token != "" {
		pr.Token = token
	}
	// Do not pass Prep.NormalizedUsername — DeliverAfterPending uses tip.Pending.
	return s.Journal.DeliverAfterPending(sink, pr)
}

// OpenSession reloads an existing journal + random-id registry for delivery-only
// retry (pending_result) or resume. Restores LastToken and Prep username from
// durable tip.Pending when present (Exact identity; Deny keeping a conflicting Prep).
func OpenSession(journalPath, idsPath string, prep Prepared) (*Session, error) {
	j, err := dialogue.OpenJournal(journalPath)
	if err != nil {
		return nil, err
	}
	ids, err := dialogue.OpenAccountRandomIDs(idsPath)
	if err != nil {
		return nil, err
	}
	s := &Session{Journal: j, Prep: prep, IDs: ids, Peer: defaultPeer, rnd: 1}
	if tip := j.Tip(); tip.Pending != nil {
		s.LastToken = tip.Pending.Token
		if tip.Pending.Username != "" {
			if prep.NormalizedUsername != "" && prep.NormalizedUsername != tip.Pending.Username {
				return nil, refuse(CodeResumeMismatch, "OpenSession prep username mismatches durable pending")
			}
			s.Prep.NormalizedUsername = tip.Pending.Username
		}
	}
	return s, nil
}

// CodeFromParser maps bfparser class to product refuse code when terminal.
func CodeFromParser(c bfparser.Class) string {
	switch c {
	case bfparser.ClassUsernameOccupied:
		return CodeUsernameOccupied
	case bfparser.ClassNameInvalid:
		return CodeNameInvalid
	case bfparser.ClassBotIdentityMismatch:
		return CodeBotIdentityMismatch
	case bfparser.ClassBotfatherUnexpected:
		return CodeBotfatherUnexpected
	case bfparser.ClassTokenParseFailed:
		return CodeTokenParseFailed
	default:
		return string(c)
	}
}

func (s *Session) nextRandom() int64 {
	s.rnd++
	return s.rnd
}

// JournalPaths returns conventional journal + random-id paths under opsRoot/opID.
func JournalPaths(opsRoot, opID string) (journalPath, idsPath string) {
	dir := filepath.Join(opsRoot, opID)
	return filepath.Join(dir, "journal.ndjson"), filepath.Join(dir, "random_ids.json")
}
